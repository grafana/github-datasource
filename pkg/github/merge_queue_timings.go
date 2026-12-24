package github

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/grafana/github-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/shurcooL/githubv4"
)

type mergeQueueTimeline struct {
	Nodes []struct {
		Type  string `graphql:"__typename"`
		Added struct {
			CreatedAt githubv4.DateTime
		} `graphql:"... on AddedToMergeQueueEvent"`
		Removed struct {
			CreatedAt githubv4.DateTime
			Reason    *string
		} `graphql:"... on RemovedFromMergeQueueEvent"`
	}
	PageInfo models.PageInfo
}

const (
	// mergeQueueSearchLimit is the most results GitHub search returns for one query.
	mergeQueueSearchLimit = 1000
	// mergeQueueRequestLimit bounds the GraphQL requests made by one query: 20 search
	// pages cover the search limit, leaving the rest for long pull request timelines.
	mergeQueueRequestLimit = 60
)

type mergeQueueSearch struct {
	Search struct {
		IssueCount int
		Nodes      []struct {
			PullRequest struct {
				ID       githubv4.ID
				Number   int64
				URL      string
				Timeline mergeQueueTimeline `graphql:"timelineItems(first: 20, itemTypes: [ADDED_TO_MERGE_QUEUE_EVENT, REMOVED_FROM_MERGE_QUEUE_EVENT])"`
			} `graphql:"... on PullRequest"`
		}
		PageInfo models.PageInfo
	} `graphql:"search(query: $query, type: ISSUE, first: 50, after: $searchCursor)"`
}

type mergeQueueTimelinePage struct {
	Node struct {
		PullRequest struct {
			Timeline mergeQueueTimeline `graphql:"timelineItems(first: 100, after: $timelineCursor, itemTypes: [ADDED_TO_MERGE_QUEUE_EVENT, REMOVED_FROM_MERGE_QUEUE_EVENT])"`
		} `graphql:"... on PullRequest"`
	} `graphql:"node(id: $id)"`
}

type mergeQueueAttempt struct {
	Number     int64
	URL        string
	EnqueuedAt time.Time
	ExitedAt   *time.Time
	ExitReason *string
}

type mergeQueueTimings struct {
	repository string
	attempts   []mergeQueueAttempt
	// truncated is set when more pull requests matched than search can return.
	truncated bool
	// budgetExhausted is set when the query stopped at its request limit.
	budgetExhausted bool
}

func (m mergeQueueTimings) Frames() data.Frames {
	duration := data.NewField("duration_seconds", nil, []*float64{})
	duration.Config = &data.FieldConfig{Unit: "s"}
	frame := data.NewFrame("merge_queue_timings",
		data.NewField("repository", nil, []string{}),
		data.NewField("pull_request_number", nil, []int64{}),
		data.NewField("pull_request_url", nil, []string{}),
		data.NewField("enqueued_at", nil, []time.Time{}),
		data.NewField("exited_at", nil, []*time.Time{}),
		data.NewField("exit_reason", nil, []*string{}),
		duration,
	)
	for _, attempt := range m.attempts {
		var seconds *float64
		if attempt.ExitedAt != nil {
			value := attempt.ExitedAt.Sub(attempt.EnqueuedAt).Seconds()
			seconds = &value
		}
		frame.AppendRow(m.repository, attempt.Number, attempt.URL, attempt.EnqueuedAt, attempt.ExitedAt, attempt.ExitReason, seconds)
	}
	if m.truncated {
		frame.AppendNotices(data.Notice{
			Severity: data.NoticeSeverityWarning,
			Text:     fmt.Sprintf("Results are incomplete: GitHub search returns at most %d pull requests. Narrow the time range.", mergeQueueSearchLimit),
		})
	}
	if m.budgetExhausted {
		frame.AppendNotices(data.Notice{
			Severity: data.NoticeSeverityWarning,
			Text:     fmt.Sprintf("Results are incomplete: the query reached its limit of %d GitHub requests. Narrow the time range.", mergeQueueRequestLimit),
		})
	}
	return data.Frames{frame}
}

type mergeQueueQuerier interface {
	Query(context.Context, any, map[string]any) error
}

// mergeQueueSort picks which pull requests survive the search limit: the newest for a
// range ending about now, otherwise those updated soonest after a historical range.
func mergeQueueSort(to, now time.Time) string {
	if now.Sub(to) < 24*time.Hour {
		return "updated-desc"
	}
	return "updated-asc"
}

// GetMergeQueueTimings returns the queue attempts that were enqueued in the time range.
// On error it also returns the attempts gathered from fully read pull requests.
func GetMergeQueueTimings(ctx context.Context, client mergeQueueQuerier, owner, repo string, from, to time.Time) (mergeQueueTimings, error) {
	result := mergeQueueTimings{repository: owner + "/" + repo}
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(repo) == "" || from.IsZero() || to.Before(from) {
		return result, nil
	}

	// A pull request enqueued in the range was created before its end and updated after
	// its start.
	search := fmt.Sprintf("is:pr repo:%s updated:>=%s created:<=%s sort:%s", result.repository, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339), mergeQueueSort(to, time.Now()))
	variables := map[string]any{"query": githubv4.String(search), "searchCursor": (*githubv4.String)(nil)}
	requests := 0
	query := func(q any, variables map[string]any) (bool, error) {
		if requests == mergeQueueRequestLimit {
			result.budgetExhausted = true
			return false, nil
		}
		requests++
		return true, client.Query(ctx, q, variables)
	}

	for {
		var page mergeQueueSearch
		ok, err := query(&page, variables)
		if err != nil {
			return result, fmt.Errorf("searching for pull requests in %s: %w", result.repository, err)
		}
		if !ok {
			return result, nil
		}
		result.truncated = page.Search.IssueCount > mergeQueueSearchLimit
		for _, node := range page.Search.Nodes {
			pr := node.PullRequest
			timeline := pr.Timeline
			// Attempts are only added once the whole timeline is read, so that a partial
			// result never shows a finished attempt as still queued.
			var attempts []mergeQueueAttempt
			// Keep the pending enqueue across timeline pages, but never across PRs.
			pending := -1
			for {
				for _, event := range timeline.Nodes {
					switch event.Type {
					case "AddedToMergeQueueEvent":
						if !event.Added.CreatedAt.IsZero() {
							pending = len(attempts)
							attempts = append(attempts, mergeQueueAttempt{Number: pr.Number, URL: pr.URL, EnqueuedAt: event.Added.CreatedAt.Time})
						}
					case "RemovedFromMergeQueueEvent":
						if pending >= 0 && !event.Removed.CreatedAt.Before(attempts[pending].EnqueuedAt) {
							attempt := &attempts[pending]
							attempt.ExitedAt = &event.Removed.CreatedAt.Time
							attempt.ExitReason = event.Removed.Reason
							pending = -1
						}
					}
				}
				if !timeline.PageInfo.HasNextPage {
					break
				}
				var next mergeQueueTimelinePage
				ok, err := query(&next, map[string]any{"id": pr.ID, "timelineCursor": &timeline.PageInfo.EndCursor})
				if err != nil {
					return result, fmt.Errorf("reading merge queue timeline for %s#%d: %w", result.repository, pr.Number, err)
				}
				if !ok {
					return result, nil
				}
				timeline = next.Node.PullRequest.Timeline
			}
			for _, attempt := range attempts {
				if !attempt.EnqueuedAt.Before(from) && !attempt.EnqueuedAt.After(to) {
					result.attempts = append(result.attempts, attempt)
				}
			}
		}
		if !page.Search.PageInfo.HasNextPage {
			return result, nil
		}
		variables["searchCursor"] = &page.Search.PageInfo.EndCursor
	}
}
