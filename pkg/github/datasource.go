package github

import (
	"context"
	"fmt"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/grafana/github-datasource/pkg/dfutil"
	githubclient "github.com/grafana/github-datasource/pkg/github/client"
	"github.com/grafana/github-datasource/pkg/github/projects"
	"github.com/grafana/github-datasource/pkg/models"
)

// Make sure Datasource implements required interfaces.
var (
	_ backend.QueryDataHandler   = (*Datasource)(nil)
	_ backend.CheckHealthHandler = (*Datasource)(nil)
)

// Datasource handles requests to GitHub
type Datasource struct {
	client *githubclient.Client
}

// HandleRepositoriesQuery is the query handler for listing GitHub Repositories
func (d *Datasource) HandleRepositoriesQuery(ctx context.Context, query *models.RepositoriesQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListRepositoriesOptions{
		Owner:      query.Owner,
		Repository: query.Repository,
	}

	return GetAllRepositories(ctx, d.client, opt)
}

// HandleIssuesQuery is the query handler for listing GitHub Issues
func (d *Datasource) HandleIssuesQuery(ctx context.Context, query *models.IssuesQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.IssueOptionsWithRepo(query.Options, query.Owner, query.Repository)
	return GetIssuesInRange(ctx, d.client, opt, req.TimeRange.From, req.TimeRange.To)
}

// HandleCommitsQuery is the query handler for listing GitHub Commits
func (d *Datasource) HandleCommitsQuery(ctx context.Context, query *models.CommitsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.CommitsOptionsWithRepo(query.Options, query.Owner, query.Repository)
	if opt.IncludeFiles {
		return GetCommitsWithFilesInRange(ctx, d.client, opt, req.TimeRange.From, req.TimeRange.To)
	}
	return GetCommitsInRange(ctx, d.client, opt, req.TimeRange.From, req.TimeRange.To)
}

// HandleCommitFilesQuery is the query handler for listing files changed in a GitHub commit
func (d *Datasource) HandleCommitFilesQuery(ctx context.Context, query *models.CommitFilesQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.CommitFilesOptionsWithRepo(query.Options, query.Owner, query.Repository)
	return GetCommitFiles(ctx, d.client, opt)
}

// HandlePullRequestFilesQuery is the query handler for listing files changed in a GitHub pull request
func (d *Datasource) HandlePullRequestFilesQuery(ctx context.Context, query *models.PullRequestFilesQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.PullRequestFilesOptionsWithRepo(query.Options, query.Owner, query.Repository)
	return GetPullRequestFiles(ctx, d.client, opt)
}

// HandleCheckRunsQuery is the query handler for listing check runs for a git reference in a GitHub repository
func (d *Datasource) HandleCheckRunsQuery(ctx context.Context, query *models.CheckRunsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.CheckRunsOptionsWithRepo(query.Options, query.Owner, query.Repository)
	return GetCheckRuns(ctx, d.client, opt)
}

// HandleCodeScanningQuery is the query handler for listing code scanning alerts of a GitHub repository
func (d *Datasource) HandleCodeScanningQuery(ctx context.Context, query *models.CodeScanningQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.CodeScanningOptionsWithRepo(query.Options, query.Owner, query.Repository)
	return GetCodeScanningAlerts(ctx, d.client, opt, req.TimeRange.From, req.TimeRange.To)
}

// HandleTagsQuery is the query handler for listing GitHub Tags
func (d *Datasource) HandleTagsQuery(ctx context.Context, query *models.TagsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListTagsOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
	}

	if req.TimeRange.From.Unix() <= 0 && req.TimeRange.To.Unix() <= 0 {
		return GetAllTags(ctx, d.client, opt)
	}

	return GetTagsInRange(ctx, d.client, opt, req.TimeRange.From, req.TimeRange.To)
}

// HandleBranchesQuery is the query handler for listing GitHub Branches
func (d *Datasource) HandleBranchesQuery(ctx context.Context, query *models.BranchesQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListBranchesOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
		Query:      query.Options.Query,
	}
	return GetAllBranches(ctx, d.client, opt)
}

// HandleWebhookDeliveriesQuery is the query handler for listing the deliveries of a GitHub webhook
func (d *Datasource) HandleWebhookDeliveriesQuery(ctx context.Context, query *models.WebhookDeliveriesQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListWebhookDeliveriesOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
		HookID:     query.Options.HookID,
		Event:      query.Options.Event,
		Status:     query.Options.Status,
	}
	return GetWebhookDeliveries(ctx, d.client, opt, req.TimeRange)
}

// HandleReleasesQuery is the query handler for listing GitHub Releases
func (d *Datasource) HandleReleasesQuery(ctx context.Context, query *models.ReleasesQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListReleasesOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
	}

	if req.TimeRange.From.Unix() <= 0 && req.TimeRange.To.Unix() <= 0 {
		return GetAllReleases(ctx, d.client, opt)
	}
	return GetReleasesInRange(ctx, d.client, opt, req.TimeRange.From, req.TimeRange.To)
}

// HandlePullRequestsQuery is the query handler for listing GitHub PullRequests
func (d *Datasource) HandlePullRequestsQuery(ctx context.Context, query *models.PullRequestsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.PullRequestOptionsWithRepo(query.Options, query.Owner, query.Repository)

	if req.TimeRange.From.Unix() <= 0 && req.TimeRange.To.Unix() <= 0 {
		return GetAllPullRequests(ctx, d.client, opt)
	}
	return GetPullRequestsInRange(ctx, d.client, opt, req.TimeRange.From, req.TimeRange.To)
}

// HandlePullRequestsForBranchesQuery is the query handler for looking up GitHub PullRequests by head branch
func (d *Datasource) HandlePullRequestsForBranchesQuery(ctx context.Context, query *models.PullRequestsForBranchesQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListPullRequestsForBranchesOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
		Branches:   query.Options.Branches,
	}
	return GetPullRequestsForBranches(ctx, d.client, opt)
}

// HandleReviewsQuery is the query handler for listing GitHub Pull Request Reviews
func (d *Datasource) HandleReviewsQuery(ctx context.Context, query *models.PullRequestsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.PullRequestOptionsWithRepo(query.Options, query.Owner, query.Repository)

	if req.TimeRange.From.Unix() <= 0 && req.TimeRange.To.Unix() <= 0 {
		return GetAllPullRequestReviews(ctx, d.client, opt)
	}
	return GetPullRequestReviewsInRange(ctx, d.client, opt, req.TimeRange.From, req.TimeRange.To)
}

// HandleContributorsQuery is the query handler for listing GitHub Contributors
func (d *Datasource) HandleContributorsQuery(ctx context.Context, query *models.ContributorsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListContributorsOptions{
		Owner:      query.Owner,
		Repository: query.Repository,
		Query:      query.Options.Query,
	}

	return GetAllContributors(ctx, d.client, opt)
}

// HandleLabelsQuery is the query handler for listing GitHub Labels
func (d *Datasource) HandleLabelsQuery(ctx context.Context, query *models.LabelsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListLabelsOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
		Query:      query.Options.Query,
	}

	return GetAllLabels(ctx, d.client, opt)
}

// HandleMilestonesQuery is the query handler for listing GitHub Milestones
func (d *Datasource) HandleMilestonesQuery(ctx context.Context, query *models.MilestonesQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListMilestonesOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
		Query:      query.Options.Query,
	}

	return GetAllMilestones(ctx, d.client, opt)
}

// HandlePackagesQuery is the query handler for listing GitHub Packages
func (d *Datasource) HandlePackagesQuery(ctx context.Context, query *models.PackagesQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt, err := models.PackagesOptionsWithRepo(query.Options, query.Owner, query.Repository)
	if err != nil {
		return nil, err
	}

	return GetAllPackages(ctx, d.client, opt)
}

// HandleVulnerabilitiesQuery is the query handler for listing GitHub Packages
func (d *Datasource) HandleVulnerabilitiesQuery(ctx context.Context, query *models.VulnerabilityQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListVulnerabilitiesOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
	}

	return GetAllVulnerabilities(ctx, d.client, opt)
}

// HandleProjectsQuery is the query handler for listing GitHub Projects
func (d *Datasource) HandleProjectsQuery(ctx context.Context, query *models.ProjectsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ProjectOptions{
		Organization: query.Options.Organization,
		Number:       query.Options.Number,
		User:         query.Options.User,
		Kind:         query.Options.Kind,
		Filters:      query.Options.Filters,
	}

	if projects.ProjectNumber(query.Options.Number) > 0 {
		return projects.GetAllProjectItems(ctx, d.client, opt)
	}
	return projects.GetAllProjects(ctx, d.client, opt)
}

// HandleStargazersQuery is the query handler for listing stargazers of a GitHub repository
func (d *Datasource) HandleStargazersQuery(ctx context.Context, query *models.StargazersQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListStargazersOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
	}

	return GetStargazers(ctx, d.client, opt, req.TimeRange)
}

// HandleWorkflowsQuery is the query handler for listing workflows of a GitHub repository
func (d *Datasource) HandleWorkflowsQuery(ctx context.Context, query *models.WorkflowsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListWorkflowsOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
		TimeField:  query.Options.TimeField,
	}

	return GetWorkflows(ctx, d.client, opt, req.TimeRange)
}

// HandleWorkflowUsageQuery is the query handler for getting the usage information of a specific workflow
func (d *Datasource) HandleWorkflowUsageQuery(ctx context.Context, query *models.WorkflowUsageQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.WorkflowUsageOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
		Workflow:   query.Options.Workflow,
	}

	return GetWorkflowUsage(ctx, d.client, opt, req.TimeRange)
}

// HandleWorkflowRunsQuery is the query handler for listing workflow runs of a GitHub repository
func (d *Datasource) HandleWorkflowRunsQuery(ctx context.Context, query *models.WorkflowRunsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.WorkflowRunsOptions{
		Repository: query.Repository,
		Owner:      query.Owner,
		Workflow:   query.Options.Workflow,
		Branch:     query.Options.Branch,
	}

	return GetWorkflowRuns(ctx, d.client, opt, req.TimeRange)
}

// HandleWorkflowJobStepsQuery lists job steps and their durations for a repository.
func (d *Datasource) HandleWorkflowJobStepsQuery(ctx context.Context, query *models.WorkflowRunsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	return GetWorkflowJobSteps(ctx, d.client, models.WorkflowRunsOptions{
		Owner: query.Owner, Repository: query.Repository, Workflow: query.Options.Workflow, Branch: query.Options.Branch,
	}, req.TimeRange)
}

// HandleDeploymentsQuery is the query handler for listing GitHub Deployments
func (d *Datasource) HandleDeploymentsQuery(ctx context.Context, query *models.DeploymentsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	opt := models.ListDeploymentsOptions{
		Repository:  query.Repository,
		Owner:       query.Owner,
		SHA:         query.Options.SHA,
		GitRef:      query.Options.GitRef,
		Task:        query.Options.Task,
		Environment: query.Options.Environment,
	}

	if req.TimeRange.From.Unix() <= 0 && req.TimeRange.To.Unix() <= 0 {
		return GetAllDeployments(ctx, d.client, opt)
	}
	return GetDeploymentsInRange(ctx, d.client, opt, req.TimeRange.From, req.TimeRange.To)
}

// HandleOrganizationsQuery is the query handler for listing GitHub Organizations
func (d *Datasource) HandleOrganizationsQuery(ctx context.Context, query *models.OrganizationsQuery, req backend.DataQuery) (dfutil.Framer, error) {
	orgs, err := GetAllOrganizations(ctx, d.client)
	if err != nil {
		return nil, err
	}
	return Organizations(orgs), nil
}

// HandleTeamMembersQuery lists members of the requested organization team.
func (d *Datasource) HandleTeamMembersQuery(ctx context.Context, query *models.TeamMembersQuery, req backend.DataQuery) (dfutil.Framer, error) {
	members, err := GetAllTeamMembers(ctx, d.client, query.Owner, query.Options.TeamSlug)
	if err != nil {
		return nil, err
	}
	return TeamMembers(members), nil
}

// CheckHealth is the health check for GitHub
func (d *Datasource) CheckHealth(ctx context.Context, req *backend.CheckHealthRequest) (*backend.CheckHealthResult, error) {
	_, err := GetAllRepositories(ctx, d.client, models.ListRepositoriesOptions{
		Owner:      "grafana",
		Repository: "github-datasource",
	})
	if err != nil {
		if strings.Contains(err.Error(), "401 Unauthorized") {
			return newHealthResult(backend.HealthStatusError, "401 Unauthorized. Check your API key/Access token")
		}
		if strings.Contains(err.Error(), "404 Not Found") {
			return newHealthResult(backend.HealthStatusError, "404 Not Found. Check the Github Enterprise Server URL")
		}
		if strings.HasSuffix(err.Error(), "no such host") {
			return newHealthResult(backend.HealthStatusError, "Unable to reach the Github Enterprise Server URL from the Grafana server. Check the Github Enterprise Server URL and/or proxy settings")
		}
		return newHealthResult(backend.HealthStatusError, fmt.Sprintf("Health check failed. %s", err.Error()))
	}

	return newHealthResult(backend.HealthStatusOk, "Data source is working")
}

// QueryData runs the query
func (d *Datasource) QueryData(ctx context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	m := GetQueryHandlers(&QueryHandler{
		Datasource: *d,
	})

	return m.QueryData(ctx, req)
}

// NewDatasource creates a new datasource for handling queries
func NewDatasource(ctx context.Context, settings models.Settings) (*Datasource, error) {
	client, err := githubclient.New(ctx, settings)
	if err != nil {
		return nil, err
	}
	return &Datasource{client: client}, nil
}

func newHealthResult(status backend.HealthStatus, message string) (*backend.CheckHealthResult, error) {
	return &backend.CheckHealthResult{
		Status:  status,
		Message: message,
	}, nil
}
