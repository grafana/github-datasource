package github

import (
	"context"
	"fmt"
	"slices"
	"sync"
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
	// workflowJobStepsConcurrency stays well under GitHub's secondary rate limits.
	workflowJobStepsConcurrency = 5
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
			Text:     fmt.Sprintf("Results are incomplete: the query reached its limit of %d job requests. Refresh to load more completed runs, or narrow the time range or set a branch or workflow filter.", workflowJobStepsRequestLimit),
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
	var selected []*googlegithub.WorkflowRun
	for _, run := range runs {
		if run != nil && run.GetID() != 0 {
			selected = append(selected, run)
		}
	}
	result.jobs, result.jobsIncomplete, err = fetchWorkflowJobs(ctx, client, owner, repo, selected)
	return result, err
}

type jobsPageRequest struct {
	run, page int
}

// fetchWorkflowJobs reads the job pages of every run, one page of each run per round,
// so that the request budget is spread across runs. Cached pages do not use the budget,
// which lets a refresh get further. On error it returns the jobs already read.
func fetchWorkflowJobs(ctx context.Context, client models.Client, owner, repo string, runs []*googlegithub.WorkflowRun) (workflowJobSteps, bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	found := make([][]*googlegithub.WorkflowJob, len(runs))
	pending := make([]jobsPageRequest, len(runs))
	for i := range runs {
		pending[i] = jobsPageRequest{i, 1}
	}
	var (
		mu         sync.Mutex
		firstErr   error
		requests   int
		incomplete bool
	)
	for len(pending) > 0 && firstErr == nil {
		var next []jobsPageRequest
		var wg sync.WaitGroup
		slots := make(chan struct{}, workflowJobStepsConcurrency)
		// done records a page; the caller holds mu.
		done := func(r jobsPageRequest, jobs []*googlegithub.WorkflowJob, nextPage int) {
			found[r.run] = append(found[r.run], jobs...)
			if nextPage != 0 {
				next = append(next, jobsPageRequest{r.run, nextPage})
			}
		}
		for _, r := range pending {
			run, opts := runs[r.run], googlegithub.ListOptions{Page: r.page, PerPage: 100}
			if jobs, nextPage, ok := client.CachedWorkflowJobs(owner, repo, run, opts); ok {
				mu.Lock()
				done(r, jobs, nextPage)
				mu.Unlock()
				continue
			}
			if requests == workflowJobStepsRequestLimit {
				incomplete = true
				continue
			}
			slots <- struct{}{}
			if ctx.Err() != nil {
				<-slots
				break
			}
			requests++
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-slots }()
				jobs, nextPage, err := client.ListWorkflowJobs(ctx, owner, repo, run, opts)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					if firstErr == nil {
						firstErr = fmt.Errorf("listing jobs for workflow run %d: %w", run.GetID(), err)
						cancel()
					}
					return
				}
				done(r, jobs, nextPage)
			}()
		}
		wg.Wait()
		if firstErr == nil && ctx.Err() != nil {
			firstErr = ctx.Err()
		}
		// Pages finish in any order, so keep the next round deterministic.
		slices.SortFunc(next, func(a, b jobsPageRequest) int { return a.run - b.run })
		pending = next
	}

	var rows workflowJobSteps
	for i, jobs := range found {
		for _, job := range jobs {
			if job != nil {
				rows = append(rows, workflowJob{run: runs[i], job: job})
			}
		}
	}
	return rows, incomplete, firstErr
}
