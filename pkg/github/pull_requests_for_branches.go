package github

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/grafana/github-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/shurcooL/githubv4"
)

// branchPullRequest is one pull request opened from a looked-up branch
type branchPullRequest struct {
	Number         int64
	State          githubv4.PullRequestState
	HeadRefName    string
	BaseRefName    string
	CreatedAt      githubv4.DateTime
	MergedAt       *githubv4.DateTime
	ClosedAt       *githubv4.DateTime
	HeadRepository *struct {
		NameWithOwner string
	}
	Title   string
	URL     string
	IsDraft bool
	// TimelineItems holds the latest time the pull request left draft, if it ever did
	TimelineItems struct {
		Nodes []struct {
			ReadyForReviewEvent struct {
				CreatedAt githubv4.DateTime
			} `graphql:"... on ReadyForReviewEvent"`
		}
	} `graphql:"timelineItems(itemTypes: [READY_FOR_REVIEW_EVENT], last: 1)"`
	// Reviews holds the first review, if there is one
	Reviews struct {
		Nodes []struct {
			SubmittedAt *githubv4.DateTime
		}
	} `graphql:"reviews(first: 1)"`
	ReviewDecision *githubv4.PullRequestReviewDecision
	Additions      int64
	Deletions      int64
	ChangedFiles   int64
	// Author and MergedBy are null when the account was deleted
	Author *struct {
		Login string
	}
	MergedBy *struct {
		Login string
	}
	Labels struct {
		Nodes []struct {
			Name string
		}
	} `graphql:"labels(first: 10)"`
	// Commits holds the head commit, whose status check rollup is null when it has no checks or statuses
	Commits struct {
		Nodes []struct {
			Commit struct {
				StatusCheckRollup *struct {
					State githubv4.StatusState
				}
			}
		}
	} `graphql:"commits(last: 1)"`
	ClosingIssuesReferences struct {
		TotalCount int64
	}
	Comments struct {
		TotalCount int64
	}
	ReviewThreads struct {
		TotalCount int64
	}
}

// readyForReviewAt is when the pull request last left draft, or nil if it never did
func (pr branchPullRequest) readyForReviewAt() *time.Time {
	if len(pr.TimelineItems.Nodes) == 0 {
		return nil
	}
	return &pr.TimelineItems.Nodes[0].ReadyForReviewEvent.CreatedAt.Time
}

// firstReviewAt is when the first review was submitted, or nil without reviews
func (pr branchPullRequest) firstReviewAt() *time.Time {
	if len(pr.Reviews.Nodes) == 0 {
		return nil
	}
	return optionalTime(pr.Reviews.Nodes[0].SubmittedAt)
}

// ciStatus is the status check rollup state of the head commit, or nil without checks or statuses
func (pr branchPullRequest) ciStatus() *string {
	if len(pr.Commits.Nodes) == 0 || pr.Commits.Nodes[0].Commit.StatusCheckRollup == nil {
		return nil
	}
	state := string(pr.Commits.Nodes[0].Commit.StatusCheckRollup.State)
	return &state
}

// labels is the comma-separated list of label names, or an empty string without labels
func (pr branchPullRequest) labels() string {
	names := make([]string, len(pr.Labels.Nodes))
	for i, label := range pr.Labels.Nodes {
		names[i] = label.Name
	}
	return strings.Join(names, ",")
}

func optionalLogin(actor *struct{ Login string }) *string {
	if actor == nil {
		return nil
	}
	return &actor.Login
}

// branchPullRequestConnection is the result of one aliased pullRequests(headRefName:) field
type branchPullRequestConnection struct {
	Nodes []branchPullRequest
}

// BranchPullRequest is a pull request returned by a Pull_Requests_For_Branches query
type BranchPullRequest struct {
	Repository    string
	DefaultBranch *string
	PullRequest   branchPullRequest
}

// BranchPullRequests is a list of pull requests looked up by head branch
type BranchPullRequests []BranchPullRequest

// Frames converts the list of pull requests to a Grafana DataFrame
func (p BranchPullRequests) Frames() data.Frames {
	frame := data.NewFrame(
		"pull_requests_for_branches",
		data.NewField("repository", nil, []string{}),
		data.NewField("head_ref", nil, []string{}),
		data.NewField("number", nil, []int64{}),
		data.NewField("state", nil, []string{}),
		data.NewField("created_at", nil, []time.Time{}),
		data.NewField("merged_at", nil, []*time.Time{}),
		data.NewField("closed_at", nil, []*time.Time{}),
		data.NewField("base_ref", nil, []string{}),
		data.NewField("head_repository", nil, []*string{}),
		data.NewField("default_branch", nil, []*string{}),
		data.NewField("title", nil, []string{}),
		data.NewField("url", nil, []string{}),
		data.NewField("is_draft", nil, []bool{}),
		data.NewField("ready_for_review_at", nil, []*time.Time{}),
		data.NewField("first_review_at", nil, []*time.Time{}),
		data.NewField("review_decision", nil, []*string{}),
		data.NewField("additions", nil, []int64{}),
		data.NewField("deletions", nil, []int64{}),
		data.NewField("changed_files", nil, []int64{}),
		data.NewField("author", nil, []*string{}),
		data.NewField("merged_by", nil, []*string{}),
		data.NewField("labels", nil, []string{}),
		data.NewField("ci_status", nil, []*string{}),
		data.NewField("linked_issues", nil, []int64{}),
		data.NewField("comments", nil, []int64{}),
		data.NewField("review_threads", nil, []int64{}),
	)

	for _, v := range p {
		pr := v.PullRequest
		var headRepository *string
		if pr.HeadRepository != nil {
			headRepository = &pr.HeadRepository.NameWithOwner
		}
		var reviewDecision *string
		if pr.ReviewDecision != nil {
			decision := string(*pr.ReviewDecision)
			reviewDecision = &decision
		}
		frame.AppendRow(
			v.Repository,
			pr.HeadRefName,
			pr.Number,
			string(pr.State),
			pr.CreatedAt.Time,
			optionalTime(pr.MergedAt),
			optionalTime(pr.ClosedAt),
			pr.BaseRefName,
			headRepository,
			v.DefaultBranch,
			pr.Title,
			pr.URL,
			pr.IsDraft,
			pr.readyForReviewAt(),
			pr.firstReviewAt(),
			reviewDecision,
			pr.Additions,
			pr.Deletions,
			pr.ChangedFiles,
			optionalLogin(pr.Author),
			optionalLogin(pr.MergedBy),
			pr.labels(),
			pr.ciStatus(),
			pr.ClosingIssuesReferences.TotalCount,
			pr.Comments.TotalCount,
			pr.ReviewThreads.TotalCount,
		)
	}

	return data.Frames{frame}
}

func optionalTime(t *githubv4.DateTime) *time.Time {
	if t == nil {
		return nil
	}
	return &t.Time
}

// queryPullRequestsForBranches builds the GraphQL query for looking up the pull requests of several branches in one request.
// githubv4 builds queries from struct types, so each branch becomes one aliased field of a struct built at runtime.
// Branch names are only ever passed as variables ($h0, $h1, ...), never written into the query text.
//
//	{
//	  repository(owner: $owner, name: $name) {
//	    nameWithOwner
//	    defaultBranchRef { name }
//	    b0: pullRequests(headRefName: $h0, first: 5, orderBy: {field: CREATED_AT, direction: DESC}) {
//	      nodes {
//	        number state headRefName baseRefName createdAt mergedAt closedAt headRepository { nameWithOwner }
//	        title url isDraft reviewDecision additions deletions changedFiles
//	        timelineItems(itemTypes: [READY_FOR_REVIEW_EVENT], last: 1) { nodes { ... on ReadyForReviewEvent { createdAt } } }
//	        reviews(first: 1) { nodes { submittedAt } }
//	        author { login } mergedBy { login }
//	        labels(first: 10) { nodes { name } }
//	        commits(last: 1) { nodes { commit { statusCheckRollup { state } } } }
//	        closingIssuesReferences { totalCount } comments { totalCount } reviewThreads { totalCount }
//	      }
//	    }
//	    b1: ...
//	  }
//	}
func queryPullRequestsForBranches(count int) reflect.Type {
	fields := []reflect.StructField{
		{Name: "NameWithOwner", Type: reflect.TypeOf("")},
		{Name: "DefaultBranchRef", Type: reflect.TypeOf((*struct{ Name string })(nil))},
	}
	for i := 0; i < count; i++ {
		fields = append(fields, reflect.StructField{
			Name: fmt.Sprintf("B%d", i),
			Type: reflect.TypeOf(branchPullRequestConnection{}),
			Tag:  reflect.StructTag(fmt.Sprintf(`graphql:"b%d: pullRequests(headRefName: $h%d, first: 5, orderBy: {field: CREATED_AT, direction: DESC})"`, i, i)),
		})
	}
	return reflect.StructOf([]reflect.StructField{{
		Name: "Repository",
		Type: reflect.StructOf(fields),
		Tag:  `graphql:"repository(owner: $owner, name: $name)"`,
	}})
}

// GetPullRequestsForBranches looks up the pull requests opened from each of the given branches in one GraphQL request.
// A branch with no pull request contributes no rows.
func GetPullRequestsForBranches(ctx context.Context, client models.Client, opts models.ListPullRequestsForBranchesOptions) (BranchPullRequests, error) {
	branches := uniqueNonEmpty(opts.Branches)
	if opts.Owner == "" || opts.Repository == "" || len(branches) == 0 {
		return BranchPullRequests{}, nil
	}
	if len(branches) > models.MaxPullRequestsForBranches {
		return nil, fmt.Errorf("pull requests for branches: %d branches requested, at most %d are allowed per query", len(branches), models.MaxPullRequestsForBranches)
	}

	variables := map[string]interface{}{
		"owner": githubv4.String(opts.Owner),
		"name":  githubv4.String(opts.Repository),
	}
	for i, branch := range branches {
		variables[fmt.Sprintf("h%d", i)] = githubv4.String(branch)
	}

	q := reflect.New(queryPullRequestsForBranches(len(branches)))
	if err := client.Query(ctx, q.Interface(), variables); err != nil {
		return nil, fmt.Errorf("listing pull requests for branches: owner=%s repo=%s: %w", opts.Owner, opts.Repository, err)
	}

	repository := q.Elem().Field(0)
	repo := repository.FieldByName("NameWithOwner").String()
	if repo == "" {
		repo = opts.Owner + "/" + opts.Repository
	}
	var defaultBranch *string
	if ref := repository.FieldByName("DefaultBranchRef"); !ref.IsNil() {
		name := ref.Elem().FieldByName("Name").String()
		defaultBranch = &name
	}

	pullRequests := BranchPullRequests{}
	for i := range branches {
		connection := repository.FieldByName(fmt.Sprintf("B%d", i)).Interface().(branchPullRequestConnection)
		for _, pr := range connection.Nodes {
			pullRequests = append(pullRequests, BranchPullRequest{
				Repository:    repo,
				DefaultBranch: defaultBranch,
				PullRequest:   pr,
			})
		}
	}
	return pullRequests, nil
}

func uniqueNonEmpty(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		if _, ok := seen[v]; v == "" || ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
