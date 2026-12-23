package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grafana/github-datasource/pkg/dfutil"
	"github.com/shurcooL/githubv4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetMergeQueueTimings(t *testing.T) {
	from := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	requests := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Query     string
			Variables map[string]any
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case request.Variables["query"] != nil && request.Variables["searchCursor"] == nil:
			requests <- "first search page"
			assert.Equal(t, "is:pr repo:github/docs updated:>=2026-11-17T00:00:00Z created:<=2026-11-18T00:00:00Z sort:updated-asc", request.Variables["query"])
			assert.Contains(t, request.Query, "ADDED_TO_MERGE_QUEUE_EVENT, REMOVED_FROM_MERGE_QUEUE_EVENT")
			_, _ = fmt.Fprint(w, `{"data":{"search":{"nodes":[{"id":"PR_1","number":1,"url":"https://github.com/github/docs/pull/1","timelineItems":{"nodes":[{"__typename":"AddedToMergeQueueEvent","createdAt":"2026-11-17T08:00:00Z"}],"pageInfo":{"hasNextPage":true,"endCursor":"more-events"}}}],"pageInfo":{"hasNextPage":true,"endCursor":"more-prs"}}}}`)
		case request.Variables["timelineCursor"] == "more-events":
			requests <- "next timeline page"
			assert.Equal(t, "PR_1", request.Variables["id"])
			assert.Contains(t, request.Query, "$id:ID!")
			_, _ = fmt.Fprint(w, `{"data":{"node":{"timelineItems":{"nodes":[{"__typename":"RemovedFromMergeQueueEvent","createdAt":"2026-11-17T08:01:30Z","reason":"failed checks"},{"__typename":"AddedToMergeQueueEvent","createdAt":"2026-11-17T08:45:01Z"},{"__typename":"RemovedFromMergeQueueEvent","createdAt":"2026-11-17T08:50:56Z","reason":"merged"}],"pageInfo":{"hasNextPage":false}}}}}`)
		case request.Variables["searchCursor"] == "more-prs":
			requests <- "next search page"
			_, _ = fmt.Fprint(w, `{"data":{"search":{"nodes":[{"id":"PR_2","number":2,"url":"https://github.com/github/docs/pull/2","timelineItems":{"nodes":[{"__typename":"AddedToMergeQueueEvent","createdAt":"2026-11-17T09:00:00Z"}],"pageInfo":{"hasNextPage":false}}},{"id":"PR_3","number":3,"url":"https://github.com/github/docs/pull/3","timelineItems":{"nodes":[],"pageInfo":{"hasNextPage":false}}}],"pageInfo":{"hasNextPage":false}}}}`)
		default:
			t.Errorf("unexpected query: %s (%v)", request.Query, request.Variables)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	result, err := GetMergeQueueTimings(t.Context(), githubv4.NewEnterpriseClient(server.URL, server.Client()), "github", "docs", from, to)
	require.NoError(t, err)
	require.Len(t, requests, 3)
	frames := result.Frames()
	require.Len(t, frames, 1)
	frame := frames[0]
	require.Equal(t, "merge_queue_timings", frame.Name)
	require.Equal(t, 3, frame.Rows())
	require.Len(t, frame.Fields, 7)
	assert.Equal(t, "github/docs", frame.Fields[0].At(1))
	assert.Equal(t, int64(1), frame.Fields[1].At(1))
	assert.Equal(t, "https://github.com/github/docs/pull/1", frame.Fields[2].At(1))
	assert.Equal(t, "duration_seconds", frame.Fields[6].Name)
	assert.Equal(t, "s", frame.Fields[6].Config.Unit)
	assert.Equal(t, 90.0, *frame.Fields[6].At(0).(*float64))
	assert.Equal(t, "failed checks", *frame.Fields[5].At(0).(*string))
	assert.Equal(t, 355.0, *frame.Fields[6].At(1).(*float64))
	assert.Equal(t, "merged", *frame.Fields[5].At(1).(*string))
	assert.Equal(t, from.Add(8*time.Hour+45*time.Minute+time.Second), frame.Fields[3].At(1))
	assert.Equal(t, int64(2), frame.Fields[1].At(2))
	assert.Nil(t, frame.Fields[4].At(2))
	assert.Nil(t, frame.Fields[5].At(2))
	assert.Nil(t, frame.Fields[6].At(2))
}

func TestGetMergeQueueTimingsWarnsPastSearchLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"data":{"search":{"issueCount":1001,"nodes":[],"pageInfo":{"hasNextPage":false}}}}`)
	}))
	defer server.Close()

	from := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	result, err := GetMergeQueueTimings(t.Context(), githubv4.NewEnterpriseClient(server.URL, server.Client()), "github", "docs", from, from.Add(time.Hour))
	require.NoError(t, err)
	notices := result.Frames()[0].Meta.Notices
	require.Len(t, notices, 1)
	assert.Contains(t, notices[0].Text, "incomplete")
}

type mergeQueueFunc func(q any, variables map[string]any) error

func (f mergeQueueFunc) Query(_ context.Context, q any, variables map[string]any) error {
	return f(q, variables)
}

func TestGetMergeQueueTimingsFiltersByEnqueueTime(t *testing.T) {
	from := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	client := mergeQueueFunc(func(q any, _ map[string]any) error {
		return json.Unmarshal([]byte(`{"Search":{"Nodes":[{"PullRequest":{"Number":1,"Timeline":{"Nodes":[
			{"Type":"AddedToMergeQueueEvent","Added":{"CreatedAt":"2026-11-16T23:59:59Z"}},
			{"Type":"AddedToMergeQueueEvent","Added":{"CreatedAt":"2026-11-17T00:00:00Z"}},
			{"Type":"AddedToMergeQueueEvent","Added":{"CreatedAt":"2026-11-17T01:00:00Z"}},
			{"Type":"AddedToMergeQueueEvent","Added":{"CreatedAt":"2026-11-17T01:00:01Z"}}]}}}]}}`), q)
	})
	result, err := GetMergeQueueTimings(t.Context(), client, "o", "r", from, to)
	require.NoError(t, err)
	require.Len(t, result.attempts, 2)
	assert.Equal(t, from, result.attempts[0].EnqueuedAt)
	assert.Equal(t, to, result.attempts[1].EnqueuedAt)
}

// endlessMergeQueue always has another search page, and fails from request failAt onwards.
func endlessMergeQueue(calls *int, failAt int) mergeQueueFunc {
	return func(q any, _ map[string]any) error {
		*calls++
		if *calls == failAt {
			return errors.New("rate limited")
		}
		return json.Unmarshal([]byte(`{"Search":{"PageInfo":{"HasNextPage":true,"EndCursor":"next"},"Nodes":[{"PullRequest":{"Number":1,"Timeline":{"Nodes":[
			{"Type":"AddedToMergeQueueEvent","Added":{"CreatedAt":"2026-11-17T00:00:00Z"}}]}}}]}}`), q)
	}
}

func TestGetMergeQueueTimingsStopsAtRequestLimit(t *testing.T) {
	from := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	calls := 0
	result, err := GetMergeQueueTimings(t.Context(), endlessMergeQueue(&calls, 0), "o", "r", from, from.Add(time.Hour))
	require.NoError(t, err)
	assert.Equal(t, mergeQueueRequestLimit, calls)
	require.Len(t, result.Frames()[0].Meta.Notices, 1)
}

func TestGetMergeQueueTimingsKeepsRowsGatheredBeforeAnError(t *testing.T) {
	from := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	calls := 0
	result, err := GetMergeQueueTimings(t.Context(), endlessMergeQueue(&calls, 3), "o", "r", from, from.Add(time.Hour))
	require.ErrorContains(t, err, "rate limited")
	response := dfutil.PartialFrameResponse(result, err)
	require.Error(t, response.Error)
	require.Len(t, response.Frames, 1)
	assert.Equal(t, 2, response.Frames[0].Rows())
}

func TestMergeQueueSort(t *testing.T) {
	now := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, "updated-desc", mergeQueueSort(now, now))
	assert.Equal(t, "updated-asc", mergeQueueSort(now.Add(-48*time.Hour), now))
}
