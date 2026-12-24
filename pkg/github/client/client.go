package githubclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bradleyfalzon/ghinstallation/v2"
	googlegithub "github.com/google/go-github/v84/github"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
	"github.com/grafana/grafana-plugin-sdk-go/backend/proxy"
	"github.com/influxdata/tdigest"
	"github.com/shurcooL/githubv4"
	"golang.org/x/oauth2"

	"github.com/grafana/github-datasource/pkg/models"
)

// Client is a wrapper of GitHub clients that can access the GraphQL and rest API.
type Client struct {
	restClient     *googlegithub.Client
	graphqlClient  *githubv4.Client
	authType       models.AuthType
	workflowJobsMu sync.Mutex
	workflowJobs   map[workflowJobsKey]workflowJobsPage
	cachedJobs     int // jobs held across all workflowJobs pages
}

const (
	conclusionSuccess   = "success"
	conclusionFailure   = "failure"
	conclusionCancelled = "cancelled"
	conclusionSkipped   = "skipped"

	runStatusCompleted = "completed"
)

var errWorkflowNotFound = errors.New("workflow not found")

// runnerPerMinuteRate is a map from a runner type to its cost per minute in USD.
var runnerPerMinuteRate = map[string]float64{
	"UBUNTU":         0.008,
	"UBUNTU_8_CORE":  0.032,
	"UBUNTU_16_CORE": 0.064,
	"UBUNTU_32_CORE": 0.128,
	"UBUNTU_64_CORE": 0.256,

	"WINDOWS":         0.016,
	"WINDOWS_8_CORE":  0.064,
	"WINDOWS_16_CORE": 0.128,
	"WINDOWS_32_CORE": 0.256,
	"WINDOWS_64_CORE": 0.512,
}

// New instantiates a new GitHub API client.
func New(ctx context.Context, settings models.Settings) (*Client, error) {
	plugin := backend.PluginConfigFromContext(ctx)
	opts, err := plugin.DataSourceInstanceSettings.HTTPClientOptions(ctx)
	if err != nil {
		return nil, err
	}

	if settings.SelectedAuthType == models.AuthTypeGithubApp {
		return createAppClient(settings, opts)
	}
	if settings.SelectedAuthType == models.AuthTypePAT {
		return createAccessTokenClient(ctx, settings, opts)
	}
	return nil, backend.DownstreamError(errors.New("access token or app token are required"))
}

func createAppClient(settings models.Settings, opts httpclient.Options) (*Client, error) {
	httpClient, err := httpclient.New(opts)
	if err != nil {
		return nil, backend.DownstreamErrorf("error creating http client: %w", err)
	}

	itr, err := ghinstallation.New(httpClient.Transport, settings.AppIdInt64, settings.InstallationIdInt64, []byte(settings.PrivateKey))
	if err != nil {
		return nil, backend.DownstreamError(errors.New("error creating token source"))
	}

	httpClient.Transport = newConditionalTransport(itr)
	if settings.GitHubURL == "" && settings.EnterpriseSubdomain == "" {
		return &Client{
			restClient:    googlegithub.NewClient(httpClient),
			graphqlClient: githubv4.NewClient(httpClient),
			authType:      models.AuthTypeGithubApp,
		}, nil
	}
	if settings.GitHubURL == "" {
		urlWithSubdomain := "https://api." + settings.EnterpriseSubdomain + ".ghe.com"
		itr.BaseURL = urlWithSubdomain
		return useGitHubEnterpriseCloudWithDataResidency(httpClient, urlWithSubdomain, models.AuthTypeGithubApp)
	}

	itr.BaseURL = fmt.Sprintf("%s/api/v3", settings.GitHubURL)

	return useGitHubEnterpriseServer(httpClient, settings.GitHubURL, models.AuthTypeGithubApp)
}

func createAccessTokenClient(ctx context.Context, settings models.Settings, opts httpclient.Options) (*Client, error) {
	src := oauth2.StaticTokenSource(
		&oauth2.Token{AccessToken: settings.AccessToken},
	)

	httpClient := oauth2.NewClient(ctx, src)

	cli := proxy.New(opts.ProxyOptions)
	if cli.SecureSocksProxyEnabled() {
		// only override the Transport if Secure Proxy is enabled.
		transport, err := httpclient.GetTransport(opts)
		if err != nil {
			return nil, backend.DownstreamErrorf("error getting the transport: %w", err)
		}

		httpClient.Transport = &oauth2.Transport{
			Base:   transport,
			Source: oauth2.ReuseTokenSource(nil, src),
		}
	}
	httpClient.Transport = newConditionalTransport(httpClient.Transport)
	if settings.GitHubURL == "" && settings.EnterpriseSubdomain == "" {
		return &Client{
			restClient:    googlegithub.NewClient(httpClient),
			graphqlClient: githubv4.NewClient(httpClient),
			authType:      models.AuthTypePAT,
		}, nil
	}
	if settings.GitHubURL == "" {
		urlWithSubdomain := "https://api." + settings.EnterpriseSubdomain + ".ghe.com"
		return useGitHubEnterpriseCloudWithDataResidency(httpClient, urlWithSubdomain, models.AuthTypePAT)
	}

	return useGitHubEnterpriseServer(httpClient, settings.GitHubURL, models.AuthTypePAT)
}

func useGitHubEnterpriseServer(httpClient *http.Client, githubUrl string, authType models.AuthType) (*Client, error) {
	restClient, err := useGitHubEnterprise(httpClient, githubUrl)
	if err != nil {
		return nil, err
	}

	return &Client{
		restClient:    restClient,
		graphqlClient: githubv4.NewEnterpriseClient(fmt.Sprintf("%s/api/graphql", githubUrl), httpClient),
		authType:      authType,
	}, nil
}

func useGitHubEnterpriseCloudWithDataResidency(httpClient *http.Client, githubUrl string, authType models.AuthType) (*Client, error) {
	restClient, err := useGitHubEnterprise(httpClient, githubUrl)
	if err != nil {
		return nil, err
	}

	return &Client{
		restClient:    restClient,
		graphqlClient: githubv4.NewEnterpriseClient(fmt.Sprintf("%s/graphql", githubUrl), httpClient),
		authType:      authType,
	}, nil
}

func useGitHubEnterprise(httpClient *http.Client, githubUrl string) (*googlegithub.Client, error) {
	_, err := url.Parse(githubUrl)
	if err != nil {
		return nil, backend.DownstreamError(errors.New("incorrect enterprise url"))
	}

	restClient, err := googlegithub.NewClient(httpClient).WithEnterpriseURLs(githubUrl, githubUrl)
	if err != nil {
		return nil, backend.DownstreamError(errors.New("instantiating enterprise rest client"))
	}
	return restClient, err
}

// Query sends a query to the GitHub GraphQL API.
func (client *Client) Query(ctx context.Context, q interface{}, variables map[string]interface{}) error {
	err := client.graphqlClient.Query(ctx, q, variables)
	if err != nil {
		return addErrorSourceToError(err, nil)
	}
	return nil
}

// ListWorkflows sends a request to the GitHub rest API to list the workflows in a specific repository.
func (client *Client) ListWorkflows(ctx context.Context, owner, repo string, opts *googlegithub.ListOptions) (*googlegithub.Workflows, *googlegithub.Response, error) {
	wf, resp, err := client.restClient.Actions.ListWorkflows(ctx, owner, repo, opts)
	if err != nil {
		return nil, nil, addErrorSourceToError(err, resp)
	}
	return wf, resp, err
}

func (client *Client) ListAllOrgRepositories(ctx context.Context, opts *googlegithub.ListOptions) ([]*googlegithub.Repository, *googlegithub.Response, error) {
	var userRepositories []*googlegithub.Repository
	var err error
	var resp *googlegithub.Response
	if client.authType == models.AuthTypeGithubApp {
		for page := 1; page != 0; {
			opts.Page = page
			res, resp, err := client.restClient.Apps.ListRepos(ctx, opts)
			if res != nil {
				userRepositories = append(userRepositories, res.Repositories...)
				page = resp.NextPage
			}
			if err != nil {
				return nil, nil, addErrorSourceToError(err, resp)
			}
		}
	} else {
		for page := 1; page != 0; {
			opts.Page = page
			res, resp, err := client.restClient.Repositories.ListByAuthenticatedUser(ctx, &googlegithub.RepositoryListByAuthenticatedUserOptions{
				ListOptions: *opts,
			})
			if res != nil {
				userRepositories = append(userRepositories, res...)
				page = resp.NextPage
			}
			if err != nil {
				return nil, nil, addErrorSourceToError(err, resp)
			}
		}

	}
	return userRepositories, resp, err
}

// ListAlertsForRepo sends a request to the GitHub rest API to list the code scanning alerts in a specific repository.
func (client *Client) ListAlertsForRepo(ctx context.Context, owner, repo string, opts *googlegithub.AlertListOptions) ([]*googlegithub.Alert, *googlegithub.Response, error) {
	alerts, resp, err := client.restClient.CodeScanning.ListAlertsForRepo(ctx, owner, repo, opts)
	if err != nil {
		return nil, nil, addErrorSourceToError(err, resp)
	}
	return alerts, resp, err
}

// ListAlertsForOrg sends a request to the GitHub rest API to list the code scanning alerts in a specific organization.
func (client *Client) ListAlertsForOrg(ctx context.Context, owner string, opts *googlegithub.AlertListOptions) ([]*googlegithub.Alert, *googlegithub.Response, error) {
	alerts, resp, err := client.restClient.CodeScanning.ListAlertsForOrg(ctx, owner, opts)
	if err != nil {
		return nil, nil, addErrorSourceToError(err, resp)
	}
	return alerts, resp, err
}

// ListDeployments sends a request to the GitHub rest API to list the deployments in a specific repository.
func (client *Client) ListDeployments(ctx context.Context, owner, repo string, opts *googlegithub.DeploymentsListOptions) ([]*googlegithub.Deployment, *googlegithub.Response, error) {
	deployments, resp, err := client.restClient.Repositories.ListDeployments(ctx, owner, repo, opts)
	if err != nil {
		return nil, nil, addErrorSourceToError(err, resp)
	}
	return deployments, resp, err
}

// ListOrgHookDeliveries sends a request to the GitHub rest API to list the deliveries of an organization webhook.
func (client *Client) ListOrgHookDeliveries(ctx context.Context, org string, hookID int64, opts *googlegithub.ListCursorOptions) ([]*googlegithub.HookDelivery, *googlegithub.Response, error) {
	deliveries, resp, err := client.restClient.Organizations.ListHookDeliveries(ctx, org, hookID, opts)
	if err != nil {
		return nil, nil, addErrorSourceToError(err, resp)
	}
	return deliveries, resp, err
}

// ListRepoHookDeliveries sends a request to the GitHub rest API to list the deliveries of a repository webhook.
func (client *Client) ListRepoHookDeliveries(ctx context.Context, owner, repo string, hookID int64, opts *googlegithub.ListCursorOptions) ([]*googlegithub.HookDelivery, *googlegithub.Response, error) {
	deliveries, resp, err := client.restClient.Repositories.ListHookDeliveries(ctx, owner, repo, hookID, opts)
	if err != nil {
		return nil, nil, addErrorSourceToError(err, resp)
	}
	return deliveries, resp, err
}

// GetCommitFiles returns the list of files changed in a specific commit.
// Note: the GitHub API returns at most 300 files for a single commit.
func (client *Client) GetCommitFiles(ctx context.Context, owner, repo, sha string, opts *googlegithub.ListOptions) ([]*googlegithub.CommitFile, *googlegithub.Response, error) {
	commit, resp, err := client.restClient.Repositories.GetCommit(ctx, owner, repo, sha, opts)
	if err != nil {
		return nil, nil, addErrorSourceToError(err, resp)
	}
	return commit.Files, resp, nil
}

// ListPullRequestFiles returns the list of files changed in a specific pull request.
func (client *Client) ListPullRequestFiles(ctx context.Context, owner, repo string, prNumber int, opts *googlegithub.ListOptions) ([]*googlegithub.CommitFile, *googlegithub.Response, error) {
	files, resp, err := client.restClient.PullRequests.ListFiles(ctx, owner, repo, prNumber, opts)
	if err != nil {
		return nil, nil, addErrorSourceToError(err, resp)
	}
	return files, resp, nil
}

// ListCheckRunsForRef sends a request to the GitHub rest API to list the check runs for a git reference.
func (client *Client) ListCheckRunsForRef(ctx context.Context, owner, repo, ref string, opts *googlegithub.ListCheckRunsOptions) (*googlegithub.ListCheckRunsResults, *googlegithub.Response, error) {
	results, resp, err := client.restClient.Checks.ListCheckRunsForRef(ctx, owner, repo, ref, opts)
	if err != nil {
		return nil, nil, addErrorSourceToError(err, resp)
	}
	return results, resp, nil
}

// GetWorkflowUsage returns the workflow usage for a specific workflow.
func (client *Client) GetWorkflowUsage(ctx context.Context, owner, repo, workflow string, timeRange backend.TimeRange) (models.WorkflowUsage, error) {
	actors := make(map[string]struct{}, 0)

	buildsPerDay := map[time.Weekday]uint64{
		time.Monday:    0,
		time.Tuesday:   0,
		time.Wednesday: 0,
		time.Thursday:  0,
		time.Friday:    0,
		time.Saturday:  0,
		time.Sunday:    0,
	}

	conclusions := map[string]uint64{
		"success":   0,
		"failure":   0,
		"cancelled": 0,
		"skipped":   0,
	}

	var usageDuration time.Duration
	var longestBuild time.Duration
	digest := tdigest.NewWithCompression(1000)
	var name string

	page := 1
	for page != 0 {
		var workflowRuns []*googlegithub.WorkflowRun
		var err error
		workflowRuns, page, err = client.getWorkflowRuns(ctx, owner, repo, workflow, "", timeRange, page)
		if err != nil {
			return models.WorkflowUsage{}, fmt.Errorf("fetching workflow runs: %w", err)
		}
		if len(workflowRuns) > 0 {
			name = *workflowRuns[0].Name
		}

		for _, run := range workflowRuns {
			if run.GetRunStartedAt().After(timeRange.To) {
				continue
			}

			if run.GetStatus() != runStatusCompleted {
				continue
			}

			conclusion := run.GetConclusion()
			if conclusion != conclusionSuccess &&
				conclusion != conclusionCancelled &&
				conclusion != conclusionFailure &&
				conclusion != conclusionSkipped {
				continue
			}

			if run.Actor != nil {
				actors[run.Actor.GetLogin()] = struct{}{}
			}

			if conclusion != conclusionSkipped {
				duration := run.GetUpdatedAt().Sub(run.GetRunStartedAt().Time)

				digest.Add(float64(duration.Milliseconds()), 1)

				if duration > longestBuild {
					longestBuild = duration
				}

				usageDuration += duration

				buildsPerDay[run.RunStartedAt.Weekday()]++
			}

			conclusions[run.GetConclusion()]++
		}
	}

	usage, response, err := client.getWorkflowUsage(ctx, owner, repo, workflow)
	if response == nil {
		return models.WorkflowUsage{}, backend.DownstreamError(errWorkflowNotFound)
	}
	if err != nil {
		if response.StatusCode == http.StatusNotFound {
			return models.WorkflowUsage{}, backend.DownstreamError(errWorkflowNotFound)
		}
		return models.WorkflowUsage{}, addErrorSourceToError(fmt.Errorf("fetching workflow usage: %w", err), response)
	}

	usagePerRunner := make(map[string]time.Duration)
	if billable := usage.GetBillable(); billable != nil {
		for runner, usage := range *billable {
			usagePerRunner[runner] = time.Duration(usage.GetTotalMS()) * time.Millisecond
		}
	}

	runs := conclusions[conclusionSuccess] +
		conclusions[conclusionFailure] +
		conclusions[conclusionCancelled] +
		conclusions[conclusionSkipped]

	var p95Duration time.Duration
	if runs > 0 {
		p95Duration = (time.Duration(int(digest.Quantile(0.95))) * time.Millisecond).Round(time.Second)
	}

	cost := 0.0
	for runner, usage := range usagePerRunner {
		cost += runnerPerMinuteRate[runner] * usage.Minutes()
	}

	return models.WorkflowUsage{
		Name:               name,
		UniqueActors:       uint64(len(actors)),
		Runs:               runs,
		SuccessfulRuns:     conclusions[conclusionSuccess],
		FailedRuns:         conclusions[conclusionFailure],
		CancelledRuns:      conclusions[conclusionCancelled],
		SkippedRuns:        conclusions[conclusionSkipped],
		LongestRunDuration: longestBuild,
		TotalRunDuration:   usageDuration,
		P95RunDuration:     p95Duration,
		RunsPerWeekday:     buildsPerDay,
		UsagePerRunner:     usagePerRunner,
		CostUSD:            cost,
	}, nil
}

func (client *Client) getWorkflowUsage(ctx context.Context, owner, repo string, workflow string) (*googlegithub.WorkflowUsage, *googlegithub.Response, error) {
	workflowID, err := strconv.ParseInt(workflow, 10, 64)
	if err == nil {
		return client.restClient.Actions.GetWorkflowUsageByID(ctx, owner, repo, workflowID)
	}

	return client.restClient.Actions.GetWorkflowUsageByFileName(ctx, owner, repo, workflow)
}

// The job cache is bounded by pages and by jobs, since a page holds up to 100 jobs.
const (
	maxCachedJobPages = 512
	maxCachedJobs     = 5000
)

type workflowJobsKey struct {
	owner, repo   string
	run, attempt  int64
	page, perPage int
}

type workflowJobsPage struct {
	jobs []*googlegithub.WorkflowJob
	next int
}

func jobsKey(owner, repo string, run *googlegithub.WorkflowRun, opts googlegithub.ListOptions) workflowJobsKey {
	return workflowJobsKey{strings.ToLower(owner), strings.ToLower(repo), run.GetID(), int64(run.GetRunAttempt()), opts.Page, opts.PerPage}
}

// CachedWorkflowJobs returns a page of a completed run attempt if it is already cached.
func (client *Client) CachedWorkflowJobs(owner, repo string, run *googlegithub.WorkflowRun, opts googlegithub.ListOptions) ([]*googlegithub.WorkflowJob, int, bool) {
	if run.GetRunAttempt() <= 0 || run.GetStatus() != runStatusCompleted {
		return nil, 0, false
	}
	client.workflowJobsMu.Lock()
	defer client.workflowJobsMu.Unlock()
	cached, found := client.workflowJobs[jobsKey(owner, repo, run, opts)]
	return cached.jobs, cached.next, found
}

// ListWorkflowJobs returns a page for the observed run attempt. Only completed,
// explicitly identified attempts are cached, per authenticated data source client.
func (client *Client) ListWorkflowJobs(ctx context.Context, owner, repo string, run *googlegithub.WorkflowRun, opts googlegithub.ListOptions) ([]*googlegithub.WorkflowJob, int, error) {
	if jobs, next, found := client.CachedWorkflowJobs(owner, repo, run, opts); found {
		return jobs, next, nil
	}
	id, attempt := run.GetID(), int64(run.GetRunAttempt())
	key := jobsKey(owner, repo, run, opts)
	cacheable := attempt > 0 && run.GetStatus() == runStatusCompleted
	var jobs *googlegithub.Jobs
	var response *googlegithub.Response
	var err error
	if attempt > 0 {
		jobs, response, err = client.restClient.Actions.ListWorkflowJobsAttempt(ctx, owner, repo, id, attempt, &opts)
	} else {
		jobs, response, err = client.restClient.Actions.ListWorkflowJobs(ctx, owner, repo, id, &googlegithub.ListWorkflowJobsOptions{Filter: "latest", ListOptions: opts})
	}
	if err != nil {
		return nil, 0, addErrorSourceToError(err, response)
	}
	if cacheable {
		client.workflowJobsMu.Lock()
		if client.workflowJobs == nil {
			client.workflowJobs = make(map[workflowJobsKey]workflowJobsPage)
		}
		// Keep memory bounded even when many dashboards query disjoint ranges.
		client.cachedJobs -= len(client.workflowJobs[key].jobs)
		delete(client.workflowJobs, key)
		for old, page := range client.workflowJobs {
			if len(client.workflowJobs) < maxCachedJobPages && client.cachedJobs+len(jobs.Jobs) <= maxCachedJobs {
				break
			}
			client.cachedJobs -= len(page.jobs)
			delete(client.workflowJobs, old)
		}
		client.workflowJobs[key] = workflowJobsPage{jobs.Jobs, response.NextPage}
		client.cachedJobs += len(jobs.Jobs)
		client.workflowJobsMu.Unlock()
	}
	return jobs.Jobs, response.NextPage, nil
}

func (client *Client) GetWorkflowRuns(ctx context.Context, owner, repo, workflow string, branch string, timeRange backend.TimeRange) ([]*googlegithub.WorkflowRun, error) {
	workflowRuns := []*googlegithub.WorkflowRun{}

	page := 1
	for page != 0 {
		workflowRunsPage, nextPage, err := client.getWorkflowRuns(ctx, owner, repo, workflow, branch, timeRange, page)
		if err != nil {
			return nil, fmt.Errorf("fetching workflow runs: %w", err)
		}

		workflowRuns = append(workflowRuns, workflowRunsPage...)

		page = nextPage
	}

	return workflowRuns, nil
}

func (client *Client) getWorkflowRuns(ctx context.Context, owner, repo, workflow string, branch string, timeRange backend.TimeRange, page int) ([]*googlegithub.WorkflowRun, int, error) {
	runs, response, err := client.ListWorkflowRunsPage(ctx, owner, repo, workflow, branch, timeRange, googlegithub.ListOptions{Page: page, PerPage: 100})
	if err != nil {
		return nil, 0, err
	}
	return runs.WorkflowRuns, response.NextPage, nil
}

// parseWorkflow accepts a blank value, a numeric ID or a workflow file name. GitHub
// also reads values such as "123w" as ID 123, so typos would match silently.
func parseWorkflow(workflow string) (int64, error) {
	lower := strings.ToLower(workflow)
	isFileName := (strings.HasSuffix(lower, ".yml") || strings.HasSuffix(lower, ".yaml")) && !strings.ContainsAny(workflow, `/\?#`)
	if workflow == "" || isFileName {
		return 0, nil
	}
	id, err := strconv.ParseInt(workflow, 10, 64)
	if err != nil || id <= 0 {
		return 0, backend.DownstreamError(fmt.Errorf("invalid workflow %q: enter a workflow ID or a .yml or .yaml file name, or leave it blank", workflow))
	}
	return id, nil
}

// ListWorkflowRunsPage fetches just the requested page, preserving the API's total and next page.
func (client *Client) ListWorkflowRunsPage(ctx context.Context, owner, repo, workflow, branch string, timeRange backend.TimeRange, page googlegithub.ListOptions) (*googlegithub.WorkflowRuns, *googlegithub.Response, error) {
	workflow = strings.TrimSpace(workflow)
	workflowID, err := parseWorkflow(workflow)
	if err != nil {
		return nil, nil, err
	}

	format := time.RFC3339
	created := fmt.Sprintf("%s..%s", timeRange.From.Format(format), timeRange.To.Format(format))

	var (
		runs     *googlegithub.WorkflowRuns
		response *googlegithub.Response
	)

	opts := &googlegithub.ListWorkflowRunsOptions{
		Created:     created,
		ListOptions: page,
		Branch:      branch,
	}
	switch {
	case workflow == "":
		runs, response, err = client.restClient.Actions.ListRepositoryWorkflowRuns(ctx, owner, repo, opts)
	case workflowID > 0:
		runs, response, err = client.restClient.Actions.ListWorkflowRunsByID(ctx, owner, repo, workflowID, opts)
	default:
		runs, response, err = client.restClient.Actions.ListWorkflowRunsByFileName(ctx, owner, repo, workflow, opts)
	}

	if err != nil {
		// If the workflow is not found, return a specific error.
		if workflow != "" && response != nil && response.StatusCode == http.StatusNotFound {
			return nil, response, backend.DownstreamError(errWorkflowNotFound)
		}
		return nil, response, addErrorSourceToError(err, response)
	}

	return runs, response, nil
}
