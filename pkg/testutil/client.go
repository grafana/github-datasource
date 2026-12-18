package testutil

import (
	"context"
	"errors"
	"testing"

	googlegithub "github.com/google/go-github/v84/github"
	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/grafana/github-datasource/pkg/models"
)

var (
	// ErrTNil is returned by TestClient.Query(...) if the `testing.T` pointer in the TestClient is nil
	ErrTNil = errors.New("t is nil")
)

// The TestClient satisfies the Client interface and implements the query function
type TestClient struct {
	T *testing.T
	// TestVariables can be used
	TestVariables func(t *testing.T, variables map[string]interface{})
	TestQuery     func(t *testing.T, q interface{})
}

// NewTestClient creates a new TestClient
func NewTestClient(t *testing.T,
	testVariables func(t *testing.T, variables map[string]interface{}),
	testQuery func(t *testing.T, q interface{}),
) *TestClient {
	return &TestClient{
		T:             t,
		TestVariables: testVariables,
		TestQuery:     testQuery,
	}
}

// Query calls the TestClient's caller-defined variables `TestVariables` and `TestQuery`
func (c *TestClient) Query(ctx context.Context, q interface{}, variables map[string]interface{}) error {
	if c.T == nil {
		return ErrTNil
	}

	if c.TestVariables != nil {
		c.TestVariables(c.T, variables)
	}

	if c.TestQuery != nil {
		c.TestQuery(c.T, q)
	}
	return nil
}

// ListWorkflows is not implemented because it is not being used at the moment.
func (c *TestClient) ListWorkflows(ctx context.Context, owner, repo string, opts *googlegithub.ListOptions) (*googlegithub.Workflows, *googlegithub.Response, error) {
	panic("unimplemented")
}

// GetWorkflowUsage is not implemented because it is not being used at the moment.
func (c *TestClient) GetWorkflowUsage(ctx context.Context, owner, repo, workflow string, timeRange backend.TimeRange) (models.WorkflowUsage, error) {
	panic("unimplemented")
}

// GetWorkflowRuns is not implemented because it is not being used at the moment.
func (c *TestClient) GetWorkflowRuns(ctx context.Context, owner, repo, workflow string, branch string, timeRange backend.TimeRange) ([]*googlegithub.WorkflowRun, error) {
	panic("unimplemented")
}

// CachedWorkflowJobs is not implemented because it is not being used at the moment.
func (c *TestClient) CachedWorkflowJobs(string, string, *googlegithub.WorkflowRun, googlegithub.ListOptions) ([]*googlegithub.WorkflowJob, int, bool) {
	panic("unimplemented")
}

func (c *TestClient) ListWorkflowRunsPage(context.Context, string, string, string, string, backend.TimeRange, googlegithub.ListOptions) (*googlegithub.WorkflowRuns, *googlegithub.Response, error) {
	panic("unimplemented")
}

func (c *TestClient) ListWorkflowJobs(context.Context, string, string, *googlegithub.WorkflowRun, googlegithub.ListOptions) ([]*googlegithub.WorkflowJob, int, error) {
	panic("unimplemented")
}

// ListAlertsForRepo is not implemented because it is not being used in tests at the moment.
func (c *TestClient) ListAlertsForRepo(ctx context.Context, owner, repo string, opts *googlegithub.AlertListOptions) ([]*googlegithub.Alert, *googlegithub.Response, error) {
	panic("unimplemented")
}

// ListAlertsForOrg is not implemented because it is not being used in tests at the moment.
func (c *TestClient) ListAlertsForOrg(ctx context.Context, owner string, opts *googlegithub.AlertListOptions) ([]*googlegithub.Alert, *googlegithub.Response, error) {
	panic("unimplemented")
}

// ListDeployments is not implemented because it is not being used in tests at the moment.
func (c *TestClient) ListDeployments(ctx context.Context, owner, repo string, opts *googlegithub.DeploymentsListOptions) ([]*googlegithub.Deployment, *googlegithub.Response, error) {
	panic("unimplemented")
}

// ListAllOrgRepositories is not implemented because it is not being used in tests at the moment.
func (c *TestClient) ListAllOrgRepositories(ctx context.Context, opts *googlegithub.ListOptions) ([]*googlegithub.Repository, *googlegithub.Response, error) {
	panic("unimplemented")
}

// GetCommitFiles is not implemented because it is not being used in tests at the moment.
func (c *TestClient) GetCommitFiles(ctx context.Context, owner, repo, sha string, opts *googlegithub.ListOptions) ([]*googlegithub.CommitFile, *googlegithub.Response, error) {
	panic("unimplemented")
}

// ListPullRequestFiles is not implemented because it is not being used in tests at the moment.
func (c *TestClient) ListPullRequestFiles(ctx context.Context, owner, repo string, prNumber int, opts *googlegithub.ListOptions) ([]*googlegithub.CommitFile, *googlegithub.Response, error) {
	panic("unimplemented")
}

// ListCheckRunsForRef is not implemented because it is not being used in tests at the moment.
func (c *TestClient) ListCheckRunsForRef(ctx context.Context, owner, repo, ref string, opts *googlegithub.ListCheckRunsOptions) (*googlegithub.ListCheckRunsResults, *googlegithub.Response, error) {
	panic("unimplemented")
}

// ListOrgHookDeliveries is not implemented because it is not being used in tests at the moment.
func (c *TestClient) ListOrgHookDeliveries(ctx context.Context, org string, hookID int64, opts *googlegithub.ListCursorOptions) ([]*googlegithub.HookDelivery, *googlegithub.Response, error) {
	panic("unimplemented")
}

// ListRepoHookDeliveries is not implemented because it is not being used in tests at the moment.
func (c *TestClient) ListRepoHookDeliveries(ctx context.Context, owner, repo string, hookID int64, opts *googlegithub.ListCursorOptions) ([]*googlegithub.HookDelivery, *googlegithub.Response, error) {
	panic("unimplemented")
}
