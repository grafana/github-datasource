package github

import (
	"context"
	"fmt"
	"time"

	googlegithub "github.com/google/go-github/v94/github"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/grafana/github-datasource/pkg/models"
)

// WorkflowsWrapper is a list of GitHub workflows
type WorkflowsWrapper []*googlegithub.Workflow

// Frames converts the list of workflows to a Grafana DataFrame
func (workflows WorkflowsWrapper) Frames() data.Frames {
	frame := data.NewFrame(
		"workflows",
		data.NewField("id", nil, []*int64{}),
		data.NewField("name", nil, []*string{}),
		data.NewField("path", nil, []*string{}),
		data.NewField("state", nil, []*string{}),
		data.NewField("created_at", nil, []*time.Time{}),
		data.NewField("updated_at", nil, []*time.Time{}),
		data.NewField("url", nil, []*string{}),
		data.NewField("html_url", nil, []*string{}),
		data.NewField("badge_url", nil, []*string{}),
	)

	for _, workflow := range workflows {
		frame.InsertRow(
			0,
			workflow.ID,
			workflow.Name,
			workflow.Path,
			workflow.State,
			workflow.CreatedAt.GetTime(),
			workflow.UpdatedAt.GetTime(),
			workflow.URL,
			workflow.HTMLURL,
			workflow.BadgeURL,
		)
	}

	frame.Meta = &data.FrameMeta{PreferredVisualization: data.VisTypeTable}
	return data.Frames{frame}
}

// GetWorkflows gets all workflows for a GitHub repository
func GetWorkflows(ctx context.Context, client models.Client, opts models.ListWorkflowsOptions, timeRange backend.TimeRange) (WorkflowsWrapper, error) {
	if opts.Owner == "" || opts.Repository == "" {
		return nil, nil
	}

	// Fetch this many workflows per page because this API endpoint does not allow filtering by time.
	// 100 is the maximum number of workflows that can be retrieved per request as specified in the GitHub API documentation.
	// Also, it's unlikely a repository will have more workflows than this.
	data, _, err := client.ListWorkflows(ctx, opts.Owner, opts.Repository, &googlegithub.ListOptions{Page: 1, PerPage: 100})
	if err != nil {
		return nil, fmt.Errorf("listing workflows: opts=%+v: %v", opts, err)
	}

	// If time field is None, return all workflows without filtering
	if opts.TimeField == models.WorkflowTimeFieldNone {
		return WorkflowsWrapper(data.Workflows), nil
	}

	// Otherwise, apply time filtering based on the selected time field
	workflows, err := keepWorkflowsInTimeRange(data.Workflows, opts.TimeField, timeRange)
	if err != nil {
		return nil, fmt.Errorf("filtering workflows by time range: timeField=%d timeRange=%+v: %v", opts.TimeField, timeRange, err)
	}

	return WorkflowsWrapper(workflows), nil
}

func keepWorkflowsInTimeRange(workflows []*googlegithub.Workflow, timeField models.WorkflowTimeField, timeRange backend.TimeRange) ([]*googlegithub.Workflow, error) {
	// If time range is empty/unset, return all workflows (similar to Tags, Releases, etc.)
	if timeRange.From.Unix() <= 0 && timeRange.To.Unix() <= 0 {
		return workflows, nil
	}

	out := make([]*googlegithub.Workflow, 0)
	nilCount := 0
	excludedCount := 0

	for _, workflow := range workflows {
		var shouldInclude bool

		switch timeField {
		case models.WorkflowCreatedAt:
			if workflow.CreatedAt == nil {
				// If filtering by CreatedAt but CreatedAt is nil, exclude the workflow
				nilCount++
				continue
			}
			// Include if CreatedAt is within the time range (inclusive)
			createdAtTime := workflow.CreatedAt.Time
			shouldInclude = !createdAtTime.Before(timeRange.From) && !createdAtTime.After(timeRange.To)
			if !shouldInclude {
				excludedCount++
			}

		case models.WorkflowUpdatedAt:
			if workflow.UpdatedAt == nil {
				// If filtering by UpdatedAt but UpdatedAt is nil, exclude the workflow
				nilCount++
				continue
			}
			// Include if UpdatedAt is within the time range (inclusive)
			updatedAtTime := workflow.UpdatedAt.Time
			shouldInclude = !updatedAtTime.Before(timeRange.From) && !updatedAtTime.After(timeRange.To)
			if !shouldInclude {
				excludedCount++
			}

		default:
			return nil, backend.DownstreamError(fmt.Errorf("unexpected time field: %d", timeField))
		}

		if shouldInclude {
			out = append(out, workflow)
		}
	}

	return out, nil
}

// WorkflowUsageWrapper is wraps the workflow usage.
type WorkflowUsageWrapper models.WorkflowUsage

// Frames converts the workflow usage to a Grafana DataFrame
func (usage WorkflowUsageWrapper) Frames() data.Frames {
	frame := data.NewFrame(
		"workflow",
		data.NewField("name", nil, []string{}),
		data.NewField("unique triggering actors", nil, []uint64{}),
		data.NewField("runs", nil, []uint64{}),
		data.NewField("current billing cycle cost (approx.)", nil, []string{}),
		data.NewField("skipped", nil, []string{}),
		data.NewField("successes", nil, []string{}),
		data.NewField("failures", nil, []string{}),
		data.NewField("cancelled", nil, []string{}),
		data.NewField("total run duration (approx.)", nil, []string{}),
		data.NewField("longest run duration (approx.)", nil, []string{}),
		data.NewField("average run duration (approx.)", nil, []string{}),
		data.NewField("p95 run duration (approx.)", nil, []string{}),
		data.NewField("runs on Sunday", nil, []uint64{}),
		data.NewField("runs on Monday", nil, []uint64{}),
		data.NewField("runs on Tuesday", nil, []uint64{}),
		data.NewField("runs on Wednesday", nil, []uint64{}),
		data.NewField("runs on Thursday", nil, []uint64{}),
		data.NewField("runs on Friday", nil, []uint64{}),
		data.NewField("runs on Saturday", nil, []uint64{}),
	)

	successRate := "No runs"
	failureRate := "No runs"
	cancelledRate := "No runs"
	skippedRate := "No runs"
	if usage.Runs > 0 {
		skippedRate = fmt.Sprintf("%d (%.2f%%)", usage.SkippedRuns, float32(usage.SkippedRuns)/float32(usage.Runs)*100.0)
	}

	var averageRunDuration time.Duration
	nonSkippedRuns := uint64(usage.Runs) - usage.SkippedRuns
	if nonSkippedRuns > 0 {
		averageRunDuration = (usage.TotalRunDuration / time.Duration(nonSkippedRuns)).Round(time.Second)
	}

	if nonSkippedRuns > 0 {
		successRate = fmt.Sprintf("%d (%.2f%%)", usage.SuccessfulRuns, float32(usage.SuccessfulRuns)/float32(nonSkippedRuns)*100.0)
		failureRate = fmt.Sprintf("%d (%.2f%%)", usage.FailedRuns, float32(usage.FailedRuns)/float32(nonSkippedRuns)*100.0)
		cancelledRate = fmt.Sprintf("%d (%.2f%%)", usage.CancelledRuns, float32(usage.CancelledRuns)/float32(nonSkippedRuns)*100.0)
	}

	frame.InsertRow(
		0,
		usage.Name,
		usage.UniqueActors,
		usage.Runs,
		fmt.Sprintf("$ %.2f", usage.CostUSD),
		skippedRate,
		successRate,
		failureRate,
		cancelledRate,
		usage.TotalRunDuration.String(),
		usage.LongestRunDuration.String(),
		averageRunDuration.String(),
		usage.P95RunDuration.String(),
		usage.RunsPerWeekday[time.Sunday],
		usage.RunsPerWeekday[time.Monday],
		usage.RunsPerWeekday[time.Tuesday],
		usage.RunsPerWeekday[time.Wednesday],
		usage.RunsPerWeekday[time.Thursday],
		usage.RunsPerWeekday[time.Friday],
		usage.RunsPerWeekday[time.Saturday],
	)

	frame.Meta = &data.FrameMeta{PreferredVisualization: data.VisTypeTable}
	return data.Frames{frame}
}

// GetWorkflowUsage return the usage for a specific workflow.
func GetWorkflowUsage(ctx context.Context, client models.Client, opts models.WorkflowUsageOptions, timeRange backend.TimeRange) (WorkflowUsageWrapper, error) {
	if opts.Owner == "" || opts.Repository == "" || opts.Workflow == "" {
		return WorkflowUsageWrapper{}, nil
	}

	data, err := client.GetWorkflowUsage(ctx, opts.Owner, opts.Repository, opts.Workflow, timeRange)
	if err != nil {
		return WorkflowUsageWrapper{}, err
	}

	return WorkflowUsageWrapper(data), nil
}

// workflowRunsSearchLimit is the most runs GitHub returns for a filtered run listing.
const workflowRunsSearchLimit = 1000

// WorkflowRunsWrapper is a list of GitHub workflow runs
type WorkflowRunsWrapper []*googlegithub.WorkflowRun

// Frames converts the list of workflow runs to a Grafana DataFrame
func (workflowRuns WorkflowRunsWrapper) Frames() data.Frames {
	frame := data.NewFrame(
		"workflow_run",
		data.NewField("id", nil, []*int64{}),
		data.NewField("name", nil, []*string{}),
		data.NewField("head_branch", nil, []*string{}),
		data.NewField("head_sha", nil, []*string{}),
		data.NewField("created_at", nil, []*time.Time{}),
		data.NewField("updated_at", nil, []*time.Time{}),
		data.NewField("run_started_at", nil, []*time.Time{}),
		data.NewField("html_url", nil, []*string{}),
		data.NewField("url", nil, []*string{}),
		data.NewField("status", nil, []*string{}),
		data.NewField("conclusion", nil, []*string{}),
		data.NewField("event", nil, []*string{}),
		data.NewField("workflow_id", nil, []*int64{}),
		data.NewField("run_number", nil, []int64{}),
	)

	for _, workflowRun := range workflowRuns {
		frame.InsertRow(
			0,
			workflowRun.ID,
			workflowRun.Name,
			workflowRun.HeadBranch,
			workflowRun.HeadSHA,
			workflowRun.CreatedAt.GetTime(),
			workflowRun.UpdatedAt.GetTime(),
			workflowRun.RunStartedAt.GetTime(),
			workflowRun.HTMLURL,
			workflowRun.URL,
			workflowRun.Status,
			workflowRun.Conclusion,
			workflowRun.Event,
			workflowRun.WorkflowID,
			int64(workflowRun.GetRunNumber()),
		)
	}

	frame.Meta = &data.FrameMeta{PreferredVisualization: data.VisTypeTable}
	return data.Frames{frame}
}

type workflowRunsResult struct {
	runs      WorkflowRunsWrapper
	truncated bool
}

func (r workflowRunsResult) Frames() data.Frames {
	frames := r.runs.Frames()
	if r.truncated {
		frames[0].AppendNotices(data.Notice{
			Severity: data.NoticeSeverityWarning,
			Text:     fmt.Sprintf("Results are incomplete: GitHub returns at most %d workflow runs per query. Narrow the time range or set a branch or workflow filter.", workflowRunsSearchLimit),
		})
	}
	return frames
}

// GetWorkflowRuns gets all workflows runs for a GitHub repository and workflow.
// On error it also returns the runs from the pages already read.
func GetWorkflowRuns(ctx context.Context, client models.Client, opts models.WorkflowRunsOptions, timeRange backend.TimeRange) (workflowRunsResult, error) {
	var result workflowRunsResult
	if opts.Owner == "" || opts.Repository == "" {
		return result, nil
	}

	for page := 1; page != 0; {
		runs, response, err := client.ListWorkflowRunsPage(ctx, opts.Owner, opts.Repository, opts.Workflow, opts.Branch, timeRange, googlegithub.ListOptions{Page: page, PerPage: 100})
		if err != nil {
			return result, fmt.Errorf("listing workflow runs: %w", err)
		}
		result.runs = append(result.runs, runs.WorkflowRuns...)
		// The empty page past the limit reports no total, so never clear the flag.
		result.truncated = result.truncated || runs.GetTotalCount() > workflowRunsSearchLimit
		page = response.NextPage
	}

	return result, nil
}
