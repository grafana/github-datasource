package github

import (
	"context"
	"errors"
	"testing"

	googlegithub "github.com/google/go-github/v94/github"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/stretchr/testify/require"

	"github.com/grafana/github-datasource/pkg/dfutil"
	"github.com/grafana/github-datasource/pkg/models"
)

type runsTestClient struct {
	models.Client
	total int
	err   error // returned from page 2
}

func (c runsTestClient) ListWorkflowRunsPage(_ context.Context, _, _, _, _ string, _ backend.TimeRange, opts googlegithub.ListOptions) (*googlegithub.WorkflowRuns, *googlegithub.Response, error) {
	if opts.Page == 2 {
		return nil, nil, c.err
	}
	next := 0
	if c.err != nil {
		next = 2
	}
	return &googlegithub.WorkflowRuns{TotalCount: &c.total, WorkflowRuns: []*googlegithub.WorkflowRun{{}}}, &googlegithub.Response{NextPage: next}, nil
}

func TestGetWorkflowRunsWarnsOnlyPastSearchLimit(t *testing.T) {
	opts := models.WorkflowRunsOptions{Owner: "o", Repository: "r"}
	for total, notices := range map[int]int{workflowRunsSearchLimit: 0, workflowRunsSearchLimit + 1: 1} {
		result, err := GetWorkflowRuns(t.Context(), runsTestClient{total: total}, opts, backend.TimeRange{})
		require.NoError(t, err)
		require.Len(t, result.Frames()[0].Meta.Notices, notices, total)
	}
}

func TestGetWorkflowRunsKeepsEarlierPagesOnError(t *testing.T) {
	result, err := GetWorkflowRuns(t.Context(), runsTestClient{err: errors.New("rate limited")}, models.WorkflowRunsOptions{Owner: "o", Repository: "r"}, backend.TimeRange{})
	require.ErrorContains(t, err, "rate limited")
	response := dfutil.PartialFrameResponse(result, err)
	require.Error(t, response.Error)
	require.Equal(t, 1, response.Frames[0].Rows())
}

func TestGetWorkflowRunsKeepsWarningAfterEmptyLastPage(t *testing.T) {
	client := emptyLastPageClient{}
	result, err := GetWorkflowRuns(t.Context(), client, models.WorkflowRunsOptions{Owner: "o", Repository: "r"}, backend.TimeRange{})
	require.NoError(t, err)
	require.True(t, result.truncated)
}

type emptyLastPageClient struct{ models.Client }

func (emptyLastPageClient) ListWorkflowRunsPage(_ context.Context, _, _, _, _ string, _ backend.TimeRange, opts googlegithub.ListOptions) (*googlegithub.WorkflowRuns, *googlegithub.Response, error) {
	if opts.Page == 2 {
		return &googlegithub.WorkflowRuns{}, &googlegithub.Response{}, nil
	}
	total := 2500
	return &googlegithub.WorkflowRuns{TotalCount: &total}, &googlegithub.Response{NextPage: 2}, nil
}
