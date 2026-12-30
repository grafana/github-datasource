package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/grafana/github-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	googlegithub "github.com/google/go-github/v94/github"
	"github.com/stretchr/testify/require"
)

type jobStepsTestClient struct {
	models.Client
	runs     []*googlegithub.WorkflowRun
	calls    []int
	jobsErr  error
	pages    int // job pages per run; 0 means 2
	failRun  int64
	cached   int // leading job pages served from the cache
	mu       sync.Mutex
	runCalls []googlegithub.ListOptions
	total    int
}

func (c *jobStepsTestClient) ListWorkflowRunsPage(_ context.Context, _, _, _, _ string, _ backend.TimeRange, opts googlegithub.ListOptions) (*googlegithub.WorkflowRuns, *googlegithub.Response, error) {
	c.runCalls = append(c.runCalls, opts)
	return &googlegithub.WorkflowRuns{WorkflowRuns: c.runs, TotalCount: googlegithub.Ptr(c.total)}, &googlegithub.Response{}, nil
}

func (c *jobStepsTestClient) CachedWorkflowJobs(_, _ string, run *googlegithub.WorkflowRun, opts googlegithub.ListOptions) ([]*googlegithub.WorkflowJob, int, bool) {
	if opts.Page > c.cached {
		return nil, 0, false
	}
	jobs, next := c.page(run, opts)
	return jobs, next, true
}

func (c *jobStepsTestClient) ListWorkflowJobs(_ context.Context, _, _ string, run *googlegithub.WorkflowRun, opts googlegithub.ListOptions) ([]*googlegithub.WorkflowJob, int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, opts.Page)
	if c.jobsErr != nil && (c.failRun == 0 || c.failRun == run.GetID()) {
		return nil, 0, c.jobsErr
	}
	jobs, next := c.page(run, opts)
	return jobs, next, nil
}

func (c *jobStepsTestClient) page(run *googlegithub.WorkflowRun, opts googlegithub.ListOptions) ([]*googlegithub.WorkflowJob, int) {
	pages := c.pages
	if pages == 0 {
		pages = 2
	}
	next := 0
	if opts.Page < pages {
		next = opts.Page + 1
	}
	job := &googlegithub.WorkflowJob{Steps: []*googlegithub.TaskStep{{Name: googlegithub.Ptr(fmt.Sprint(run.GetID()))}}}
	return []*googlegithub.WorkflowJob{job}, next
}

func TestGetWorkflowJobSteps(t *testing.T) {
	t.Run("truncates and warns", func(t *testing.T) {
		client := &jobStepsTestClient{total: workflowJobStepsRunLimit + 1}
		for i := int64(1); i <= workflowJobStepsRunLimit; i++ {
			client.runs = append(client.runs, &googlegithub.WorkflowRun{ID: googlegithub.Ptr(i)})
		}
		result, err := getWorkflowJobSteps(t.Context(), client, "owner", "repo", "", "", backend.TimeRange{})
		require.NoError(t, err)
		frame := result.Frames()[0]
		require.Equal(t, 2*workflowJobStepsRunLimit, frame.Rows())
		require.Equal(t, []googlegithub.ListOptions{{Page: 1, PerPage: 50}}, client.runCalls)
		require.Len(t, frame.Meta.Notices, 1)
		require.Equal(t, data.NoticeSeverityWarning, frame.Meta.Notices[0].Severity)
	})
	t.Run("stops at the job request budget and warns", func(t *testing.T) {
		client := &jobStepsTestClient{pages: workflowJobStepsRequestLimit + 1, runs: []*googlegithub.WorkflowRun{{ID: googlegithub.Ptr(int64(12))}}}
		result, err := getWorkflowJobSteps(t.Context(), client, "owner", "repo", "", "", backend.TimeRange{})
		require.NoError(t, err)
		require.Len(t, client.calls, workflowJobStepsRequestLimit)
		frame := result.Frames()[0]
		require.Equal(t, workflowJobStepsRequestLimit, frame.Rows())
		require.Len(t, frame.Meta.Notices, 1)
		require.Contains(t, frame.Meta.Notices[0].Text, "incomplete")
	})
	t.Run("cached pages do not use the budget", func(t *testing.T) {
		client := &jobStepsTestClient{cached: 50, pages: workflowJobStepsRequestLimit + 50, runs: []*googlegithub.WorkflowRun{{ID: googlegithub.Ptr(int64(12))}}}
		result, err := getWorkflowJobSteps(t.Context(), client, "owner", "repo", "", "", backend.TimeRange{})
		require.NoError(t, err)
		require.Len(t, client.calls, workflowJobStepsRequestLimit)
		require.Equal(t, workflowJobStepsRequestLimit+50, result.Frames()[0].Rows())
		require.Empty(t, result.Frames()[0].Meta.Notices)
	})
	t.Run("keeps other runs when one fails, in run order", func(t *testing.T) {
		client := &jobStepsTestClient{pages: 1, jobsErr: errors.New("rate limited"), failRun: 5}
		for i := int64(1); i <= 5; i++ {
			client.runs = append(client.runs, &googlegithub.WorkflowRun{ID: googlegithub.Ptr(i)})
		}
		result, err := getWorkflowJobSteps(t.Context(), client, "owner", "repo", "", "", backend.TimeRange{})
		require.ErrorContains(t, err, "workflow run 5")
		require.Len(t, result.jobs, 4)
		for i, row := range result.jobs {
			require.Equal(t, int64(i+1), row.run.GetID())
		}
	})
	t.Run("job pagination", func(t *testing.T) {
		client := &jobStepsTestClient{runs: []*googlegithub.WorkflowRun{{ID: googlegithub.Ptr(int64(12))}}}
		result, err := getWorkflowJobSteps(t.Context(), client, "owner", "repo", "", "", backend.TimeRange{})
		require.NoError(t, err)
		require.Equal(t, []int{1, 2}, client.calls)
		require.Equal(t, 2, result.Frames()[0].Rows())
	})
	t.Run("wraps job error with run ID", func(t *testing.T) {
		sentinel := errors.New("request failed")
		client := &jobStepsTestClient{jobsErr: sentinel, runs: []*googlegithub.WorkflowRun{{ID: googlegithub.Ptr(int64(12))}}}
		_, err := getWorkflowJobSteps(t.Context(), client, "owner", "repo", "", "", backend.TimeRange{})
		require.ErrorIs(t, err, sentinel)
		require.ErrorContains(t, err, "workflow run 12")
	})
}

func TestWorkflowJobStepsFrame(t *testing.T) {
	var job googlegithub.WorkflowJob
	require.NoError(t, json.Unmarshal([]byte(`{"id":45,"name":"Build (linux)","run_attempt":2,"steps":[{"name":"Build","number":1,"status":"completed","conclusion":"success","started_at":"2026-11-17T08:00:00Z","completed_at":"2026-11-17T08:02:30Z"},{"name":"Publish","number":2,"status":"in_progress","started_at":"2026-11-17T08:03:00Z"},{"name":"Optional","number":3,"status":"completed","conclusion":"skipped","started_at":"2026-11-17T08:03:00Z","completed_at":"2026-11-17T08:03:00Z"}]}`), &job))
	run := &googlegithub.WorkflowRun{ID: googlegithub.Ptr(int64(12)), WorkflowID: googlegithub.Ptr(int64(34)), Name: googlegithub.Ptr("CI")}
	steps := workflowJobSteps{{run: run, job: &job}}
	frame := steps.Frames()[0]
	require.Equal(t, "workflow_job_steps", frame.Name)
	require.Equal(t, 3, frame.Rows())
	fields := map[string]int{}
	for i, field := range frame.Fields {
		fields[field.Name] = i
	}
	require.Equal(t, int64(34), frame.Fields[fields["workflow_id"]].At(0))
	require.Equal(t, int64(12), frame.Fields[fields["run_id"]].At(0))
	require.Equal(t, int64(2), frame.Fields[fields["run_attempt"]].At(0))
	require.Equal(t, "Build (linux)", frame.Fields[fields["job_name"]].At(0))
	duration := frame.Fields[fields["duration_seconds"]]
	require.Equal(t, "s", duration.Config.Unit)
	require.Equal(t, 150.0, *duration.At(0).(*float64))
	require.Nil(t, duration.At(1))
	require.Nil(t, duration.At(2))
}
