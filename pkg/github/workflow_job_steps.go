package github

import (
	"context"
	"fmt"
	"time"

	googlegithub "github.com/google/go-github/v84/github"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/grafana/github-datasource/pkg/models"
)

const (
	workflowJobStepsRunLimit = 50
	// workflowJobStepsRequestLimit bounds the job pages fetched by one query,
	// because every run costs at least one request and large matrices cost more.
	workflowJobStepsRequestLimit = 100
)

type workflowJob struct {
	run *googlegithub.WorkflowRun
	job *googlegithub.WorkflowJob
}

type workflowJobSteps []workflowJob

func (jobs workflowJobSteps) Frames() data.Frames {
	duration := data.NewField("duration_seconds", nil, []*float64{})
	duration.Config = &data.FieldConfig{Unit: "s"}
	frame := data.NewFrame("workflow_job_steps",
		data.NewField("workflow_id", nil, []int64{}),
		data.NewField("workflow_name", nil, []string{}),
		data.NewField("run_id", nil, []int64{}),
		data.NewField("run_attempt", nil, []int64{}),
		data.NewField("job_id", nil, []int64{}),
		data.NewField("job_name", nil, []string{}),
		data.NewField("job_url", nil, []string{}),
		data.NewField("step_number", nil, []int64{}),
		data.NewField("step_name", nil, []string{}),
		data.NewField("status", nil, []string{}),
		data.NewField("conclusion", nil, []string{}),
		data.NewField("started_at", nil, []*time.Time{}),
		data.NewField("completed_at", nil, []*time.Time{}),
		duration,
	)
	frame.Meta = &data.FrameMeta{PreferredVisualization: data.VisTypeTable}
	for _, row := range jobs {
		for _, step := range row.job.Steps {
			if step == nil {
				continue
			}
			start, end := step.StartedAt.GetTime(), step.CompletedAt.GetTime()
			var seconds *float64
			if step.GetConclusion() != "skipped" && start != nil && end != nil && !start.IsZero() && !end.Before(*start) {
				seconds = googlegithub.Ptr(end.Sub(*start).Seconds())
			}
			frame.AppendRow(row.run.GetWorkflowID(), row.run.GetName(), row.run.GetID(), row.job.GetRunAttempt(),
				row.job.GetID(), row.job.GetName(), row.job.GetHTMLURL(), step.GetNumber(), step.GetName(),
				step.GetStatus(), step.GetConclusion(), start, end, seconds)
		}
	}
	return data.Frames{frame}
}

type workflowJobStepsResult struct {
	jobs      workflowJobSteps
	truncated bool
	// jobsIncomplete is set when the job request budget ran out.
	jobsIncomplete bool
}

func (r workflowJobStepsResult) Frames() data.Frames {
	frames := r.jobs.Frames()
	if r.truncated {
		frames[0].AppendNotices(data.Notice{
			Severity: data.NoticeSeverityWarning,
			Text:     fmt.Sprintf("Showing job steps for the %d most recent matching workflow runs. Narrow the time range or set a branch or workflow filter.", workflowJobStepsRunLimit),
		})
	}
	if r.jobsIncomplete {
		frames[0].AppendNotices(data.Notice{
			Severity: data.NoticeSeverityWarning,
			Text:     fmt.Sprintf("Results are incomplete: the query reached its limit of %d job requests. Narrow the time range or set a branch or workflow filter.", workflowJobStepsRequestLimit),
		})
	}
	return frames
}

// GetWorkflowJobSteps gets the jobs and steps for the most recent matching runs.
func GetWorkflowJobSteps(ctx context.Context, client models.Client, opts models.WorkflowRunsOptions, timeRange backend.TimeRange) (workflowJobStepsResult, error) {
	return getWorkflowJobSteps(ctx, client, opts.Owner, opts.Repository, opts.Workflow, opts.Branch, timeRange)
}

func getWorkflowJobSteps(ctx context.Context, client models.Client, owner, repo, workflow, branch string, timeRange backend.TimeRange) (workflowJobStepsResult, error) {
	var result workflowJobStepsResult
	if owner == "" || repo == "" {
		return result, nil
	}
	page, response, err := client.ListWorkflowRunsPage(ctx, owner, repo, workflow, branch, timeRange, googlegithub.ListOptions{Page: 1, PerPage: workflowJobStepsRunLimit})
	if err != nil {
		return result, fmt.Errorf("listing workflow runs for job steps: %w", err)
	}
	runs := page.WorkflowRuns
	result.truncated = page.GetTotalCount() > workflowJobStepsRunLimit || response.NextPage != 0 || len(runs) > workflowJobStepsRunLimit
	if len(runs) > workflowJobStepsRunLimit {
		runs = runs[:workflowJobStepsRunLimit]
	}
	requests := 0
	for _, run := range runs {
		if run == nil || run.GetID() == 0 {
			continue
		}
		for page := 1; page != 0; {
			if requests == workflowJobStepsRequestLimit {
				result.jobsIncomplete = true
				return result, nil
			}
			requests++
			jobs, next, err := client.ListWorkflowJobs(ctx, owner, repo, run, googlegithub.ListOptions{Page: page, PerPage: 100})
			if err != nil {
				return workflowJobStepsResult{}, fmt.Errorf("listing jobs for workflow run %d: %w", run.GetID(), err)
			}
			for _, job := range jobs {
				if job != nil {
					result.jobs = append(result.jobs, workflowJob{run: run, job: job})
				}
			}
			page = next
		}
	}
	return result, nil
}
