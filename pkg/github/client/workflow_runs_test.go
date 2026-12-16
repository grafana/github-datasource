package githubclient

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	googlegithub "github.com/google/go-github/v84/github"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListWorkflowJobsCachesCompletedAttempts(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		assert.Equal(t, "100", r.URL.Query().Get("per_page"))
		switch r.URL.Path {
		case "/api/v3/repos/acme/widget/actions/runs/11/attempts/1/jobs":
			w.Header().Set("Link", fmt.Sprintf("<http://%s%s?page=2>; rel=\"next\"", r.Host, r.URL.Path))
			_, _ = fmt.Fprint(w, `{"jobs":[{"id":20,"run_attempt":1}]}`)
		case "/api/v3/repos/acme/widget/actions/runs/11/attempts/2/jobs":
			_, _ = fmt.Fprint(w, `{"jobs":[{"id":21,"run_attempt":2}]}`)
		case "/api/v3/repos/acme/widget/actions/runs/11/jobs":
			assert.Equal(t, "latest", r.URL.Query().Get("filter"))
			_, _ = fmt.Fprint(w, `{"jobs":[{"id":21,"run_attempt":2}]}`)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	rest, err := googlegithub.NewClient(server.Client()).WithEnterpriseURLs(server.URL, server.URL)
	require.NoError(t, err)
	client := &Client{restClient: rest}
	opts := googlegithub.ListOptions{Page: 1, PerPage: 100}
	run := &googlegithub.WorkflowRun{ID: googlegithub.Ptr(int64(11)), RunAttempt: googlegithub.Ptr(1), Status: googlegithub.Ptr("completed")}
	for range 2 {
		jobs, next, err := client.ListWorkflowJobs(t.Context(), "acme", "widget", run, opts)
		require.NoError(t, err)
		require.Equal(t, 2, next)
		require.Len(t, jobs, 1)
		require.Equal(t, int64(20), jobs[0].GetID())
	}
	require.Equal(t, 1, calls, "completed attempt should be served from cache on refresh")

	run.RunAttempt = googlegithub.Ptr(2)
	run.Status = googlegithub.Ptr("in_progress")
	for range 2 {
		jobs, next, err := client.ListWorkflowJobs(t.Context(), "acme", "widget", run, opts)
		require.NoError(t, err)
		require.Zero(t, next)
		require.Len(t, jobs, 1)
		require.Equal(t, int64(21), jobs[0].GetID())
	}
	require.Equal(t, 3, calls, "new and in-progress attempts must bypass old cached results")

	run.RunAttempt = nil
	run.Status = googlegithub.Ptr("completed")
	for range 2 {
		_, _, err := client.ListWorkflowJobs(t.Context(), "acme", "widget", run, opts)
		require.NoError(t, err)
	}
	require.Equal(t, 5, calls, "the mutable latest endpoint must not be cached")
}

func TestGetWorkflowRunsEndpoints(t *testing.T) {
	const base = "/api/v3/repos/acme/widget/actions/"
	for _, tc := range []struct {
		name, workflow, path string
	}{
		{"all workflows", "", base + "runs"},
		{"blank workflow", "  ", base + "runs"},
		{"by id", "42", base + "workflows/42/runs"},
		{"by filename", "ci.yml", base + "workflows/ci.yml/runs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path {
					t.Errorf("request path = %q, want %q", r.URL.Path, tc.path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				params := r.URL.Query()
				assert.Equal(t, "main", params.Get("branch"))
				assert.Equal(t, "100", params.Get("per_page"))
				assert.Equal(t, "2026-11-16T00:00:00Z..2026-11-17T00:00:00Z", params.Get("created"))
				w.Header().Set("Content-Type", "application/json")
				switch params.Get("page") {
				case "1":
					w.Header().Set("Link", fmt.Sprintf("<http://%s%s?page=2>; rel=\"next\"", r.Host, r.URL.Path))
					_, _ = fmt.Fprint(w, `{"total_count":2,"workflow_runs":[{"id":11,"workflow_id":42}]}`)
				case "2":
					_, _ = fmt.Fprint(w, `{"total_count":2,"workflow_runs":[{"id":12,"workflow_id":43}]}`)
				default:
					t.Errorf("unexpected page %q", params.Get("page"))
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			rest, err := googlegithub.NewClient(server.Client()).WithEnterpriseURLs(server.URL, server.URL)
			require.NoError(t, err)
			client := &Client{restClient: rest}
			from := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
			runs, err := client.GetWorkflowRuns(t.Context(), "acme", "widget", tc.workflow, "main", backend.TimeRange{From: from, To: from.Add(24 * time.Hour)})
			require.NoError(t, err)
			require.Len(t, runs, 2)
			assert.Equal(t, int64(11), runs[0].GetID())
			assert.Equal(t, int64(43), runs[1].GetWorkflowID())
		})
	}
}

func TestParseWorkflow(t *testing.T) {
	for _, valid := range []string{"", "42", "ci.yml", "Release.YAML"} {
		_, err := parseWorkflow(valid)
		assert.NoError(t, err, valid)
	}
	for _, invalid := range []string{"137535905w", "CI", "-1", "0", "../x.yml", "a/b.yaml", `a\b.yml`, "x?y.yml", "x#y.yaml"} {
		_, err := parseWorkflow(invalid)
		assert.Error(t, err, invalid)
	}
}
