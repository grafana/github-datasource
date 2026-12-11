package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/grafana/github-datasource/pkg/models"
	"github.com/grafana/github-datasource/pkg/testutil"
	"github.com/shurcooL/githubv4"
)

// graphqlClient sends Query through a real githubv4 client so the runtime-built query struct is encoded and decoded for real.
type graphqlClient struct {
	*testutil.TestClient
	gql *githubv4.Client
}

func (c *graphqlClient) Query(ctx context.Context, q interface{}, variables map[string]interface{}) error {
	return c.gql.Query(ctx, q, variables)
}

type graphqlRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables"`
}

func newGraphQLServer(t *testing.T, response string, got *graphqlRequest) models.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(got); err != nil {
			t.Errorf("decoding request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	return &graphqlClient{
		TestClient: testutil.NewTestClient(t, nil, nil),
		gql:        githubv4.NewEnterpriseClient(server.URL, server.Client()),
	}
}

const pullRequestsForBranchesResponse = `{"data":{"repository":{
  "nameWithOwner":"example-org/example-repo",
  "defaultBranchRef":{"name":"main"},
  "b0":{"nodes":[
    {"number":12,"state":"MERGED","headRefName":"feat/a","baseRefName":"main","createdAt":"2026-10-01T10:00:00Z","mergedAt":"2026-10-02T10:00:00Z","closedAt":"2026-10-02T10:00:00Z","headRepository":{"nameWithOwner":"example-org/example-repo"},"title":"feat: add a widget",
     "url":"https://github.example.com/example-org/example-repo/pull/12","isDraft":false,"reviewDecision":"APPROVED","additions":120,"deletions":30,"changedFiles":4,
     "timelineItems":{"nodes":[{"createdAt":"2026-10-01T12:00:00Z"}]},"reviews":{"nodes":[{"submittedAt":"2026-10-01T15:00:00Z"}]},
     "author":{"login":"alice"},"mergedBy":{"login":"bob"},"labels":{"nodes":[{"name":"enhancement"},{"name":"area/ui"}]},
     "commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"SUCCESS"}}}]},
     "closingIssuesReferences":{"totalCount":2},"comments":{"totalCount":5},"reviewThreads":{"totalCount":3}},
    {"number":7,"state":"CLOSED","headRefName":"feat/a","baseRefName":"main","createdAt":"2026-09-01T10:00:00Z","mergedAt":null,"closedAt":"2026-09-03T10:00:00Z","headRepository":null,"title":"Widget experiment",
     "url":"https://github.example.com/example-org/example-repo/pull/7","isDraft":false,"reviewDecision":null,"additions":1,"deletions":0,"changedFiles":1,
     "timelineItems":{"nodes":[]},"reviews":{"nodes":[]},
     "author":null,"mergedBy":null,"labels":{"nodes":[]},
     "commits":{"nodes":[{"commit":{"statusCheckRollup":null}}]},
     "closingIssuesReferences":{"totalCount":0},"comments":{"totalCount":0},"reviewThreads":{"totalCount":0}}
  ]},
  "b1":{"nodes":[]},
  "b2":{"nodes":[
    {"number":30,"state":"OPEN","headRefName":"fix/\"quoted\" $x","baseRefName":"release-1.0","createdAt":"2026-10-05T10:00:00Z","mergedAt":null,"closedAt":null,"headRepository":{"nameWithOwner":"someone/example-repo"},"title":"fix: handle quoted branch names",
     "url":"https://github.example.com/example-org/example-repo/pull/30","isDraft":true,"reviewDecision":"CHANGES_REQUESTED","additions":8,"deletions":2,"changedFiles":1,
     "timelineItems":{"nodes":[]},"reviews":{"nodes":[{"submittedAt":null}]},
     "author":{"login":"carol"},"mergedBy":null,"labels":{"nodes":[{"name":"bug"}]},
     "commits":{"nodes":[]},
     "closingIssuesReferences":{"totalCount":1},"comments":{"totalCount":1},"reviewThreads":{"totalCount":0}}
  ]}
}}}`

func TestGetPullRequestsForBranches(t *testing.T) {
	var got graphqlRequest
	client := newGraphQLServer(t, pullRequestsForBranchesResponse, &got)

	branches := []string{"feat/a", "no-pr", `fix/"quoted" $x`, "feat/a", ""}
	prs, err := GetPullRequestsForBranches(context.Background(), client, models.ListPullRequestsForBranchesOptions{
		Owner:      "example-org",
		Repository: "example-repo",
		Branches:   branches,
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("branch names are variables, never query text", func(t *testing.T) {
		for _, b := range []string{"feat/a", "no-pr", "quoted"} {
			if strings.Contains(got.Query, b) {
				t.Errorf("query text contains branch %q: %s", b, got.Query)
			}
		}
		for i, b := range []string{"feat/a", "no-pr", `fix/"quoted" $x`} {
			if v := got.Variables[fmt.Sprintf("h%d", i)]; v != b {
				t.Errorf("variable h%d = %v, want %q", i, v, b)
			}
		}
		if _, ok := got.Variables["h3"]; ok {
			t.Error("duplicate and empty branches must be dropped before building the query")
		}
		for _, want := range []string{
			"$h0:String!",
			"b0: pullRequests(headRefName: $h0, first: 5",
			"repository(owner: $owner, name: $name)",
			"defaultBranchRef{name}",
			"headRepository{nameWithOwner},title,url,isDraft,",
			"timelineItems(itemTypes: [READY_FOR_REVIEW_EVENT], last: 1){nodes{... on ReadyForReviewEvent{createdAt}}}",
			"reviews(first: 1){nodes{submittedAt}}",
			"reviewDecision,additions,deletions,changedFiles,author{login},mergedBy{login}",
			"labels(first: 10){nodes{name}}",
			"commits(last: 1){nodes{commit{statusCheckRollup{state}}}}",
			"closingIssuesReferences{totalCount},comments{totalCount},reviewThreads{totalCount}",
		} {
			if !strings.Contains(got.Query, want) {
				t.Errorf("query missing %q: %s", want, got.Query)
			}
		}
	})

	t.Run("rows", func(t *testing.T) {
		if len(prs) != 3 {
			t.Fatalf("got %d pull requests, want 3", len(prs))
		}
		if prs[0].Repository != "example-org/example-repo" || prs[0].DefaultBranch == nil || *prs[0].DefaultBranch != "main" {
			t.Errorf("repository/default branch = %q/%v", prs[0].Repository, prs[0].DefaultBranch)
		}
		if prs[0].PullRequest.MergedAt == nil || prs[1].PullRequest.MergedAt != nil {
			t.Error("merged_at must be set only on the merged pull request")
		}
		if prs[1].PullRequest.HeadRepository != nil {
			t.Error("a deleted head repository must decode as nil")
		}
		if prs[2].PullRequest.HeadRepository.NameWithOwner != "someone/example-repo" {
			t.Error("fork head repository not decoded")
		}
		if prs[0].PullRequest.Title != "feat: add a widget" {
			t.Errorf("title = %q", prs[0].PullRequest.Title)
		}
	})

	t.Run("pull request details", func(t *testing.T) {
		merged, draft := prs[0].PullRequest, prs[2].PullRequest
		if merged.URL != "https://github.example.com/example-org/example-repo/pull/12" || merged.IsDraft || !draft.IsDraft {
			t.Errorf("url/is_draft = %q/%v/%v", merged.URL, merged.IsDraft, draft.IsDraft)
		}
		if at := merged.readyForReviewAt(); at == nil || !at.Equal(time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)) {
			t.Errorf("ready_for_review_at = %v", at)
		}
		if at := merged.firstReviewAt(); at == nil || !at.Equal(time.Date(2026, 10, 1, 15, 0, 0, 0, time.UTC)) {
			t.Errorf("first_review_at = %v", at)
		}
		if merged.ReviewDecision == nil || *merged.ReviewDecision != githubv4.PullRequestReviewDecisionApproved {
			t.Errorf("review_decision = %v", merged.ReviewDecision)
		}
		if merged.Additions != 120 || merged.Deletions != 30 || merged.ChangedFiles != 4 {
			t.Errorf("additions/deletions/changed_files = %d/%d/%d", merged.Additions, merged.Deletions, merged.ChangedFiles)
		}
		if login := optionalLogin(merged.Author); login == nil || *login != "alice" {
			t.Errorf("author = %v", login)
		}
		if login := optionalLogin(merged.MergedBy); login == nil || *login != "bob" {
			t.Errorf("merged_by = %v", login)
		}
		if labels := merged.labels(); labels != "enhancement,area/ui" {
			t.Errorf("labels = %q", labels)
		}
		if status := merged.ciStatus(); status == nil || *status != "SUCCESS" {
			t.Errorf("ci_status = %v", status)
		}
		if merged.ClosingIssuesReferences.TotalCount != 2 || merged.Comments.TotalCount != 5 || merged.ReviewThreads.TotalCount != 3 {
			t.Errorf("linked_issues/comments/review_threads = %d/%d/%d", merged.ClosingIssuesReferences.TotalCount, merged.Comments.TotalCount, merged.ReviewThreads.TotalCount)
		}
	})

	t.Run("missing pull request details are null", func(t *testing.T) {
		closed, draft := prs[1].PullRequest, prs[2].PullRequest
		if closed.readyForReviewAt() != nil {
			t.Error("ready_for_review_at must be null when the pull request never left draft")
		}
		if closed.firstReviewAt() != nil {
			t.Error("first_review_at must be null without reviews")
		}
		if draft.firstReviewAt() != nil {
			t.Error("first_review_at must be null when the first review is not submitted")
		}
		if closed.ReviewDecision != nil {
			t.Error("review_decision must be null when GitHub returns none")
		}
		if optionalLogin(closed.Author) != nil || optionalLogin(closed.MergedBy) != nil {
			t.Error("author and merged_by must be null for a deleted or missing account")
		}
		if closed.labels() != "" {
			t.Errorf("labels = %q, want empty", closed.labels())
		}
		if closed.ciStatus() != nil {
			t.Error("ci_status must be null without a status check rollup")
		}
		if draft.ciStatus() != nil {
			t.Error("ci_status must be null without commits")
		}
	})

	testutil.CheckGoldenFramer(t, "pull_requests_for_branches", prs)
}

func TestGetPullRequestsForBranchesNullDefaultBranch(t *testing.T) {
	var got graphqlRequest
	client := newGraphQLServer(t, `{"data":{"repository":{"nameWithOwner":"grafana/empty","defaultBranchRef":null,"b0":{"nodes":[]}}}}`, &got)

	prs, err := GetPullRequestsForBranches(context.Background(), client, models.ListPullRequestsForBranchesOptions{
		Owner: "grafana", Repository: "empty", Branches: []string{"x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(prs) != 0 {
		t.Fatalf("got %d pull requests, want 0", len(prs))
	}
}

func TestGetPullRequestsForBranchesLimits(t *testing.T) {
	client := testutil.NewTestClient(t, nil, func(t *testing.T, _ interface{}) {
		t.Error("no GitHub request may be sent")
	})

	t.Run("missing input returns nothing", func(t *testing.T) {
		for _, opts := range []models.ListPullRequestsForBranchesOptions{
			{Repository: "example-repo", Branches: []string{"a"}},
			{Owner: "grafana", Branches: []string{"a"}},
			{Owner: "example-org", Repository: "example-repo", Branches: []string{""}},
		} {
			prs, err := GetPullRequestsForBranches(context.Background(), client, opts)
			if err != nil || len(prs) != 0 {
				t.Errorf("%+v: got %d rows, err %v", opts, len(prs), err)
			}
		}
	})

	t.Run("too many branches", func(t *testing.T) {
		branches := make([]string, models.MaxPullRequestsForBranches+1)
		for i := range branches {
			branches[i] = fmt.Sprintf("b%d", i)
		}
		_, err := GetPullRequestsForBranches(context.Background(), client, models.ListPullRequestsForBranchesOptions{
			Owner: "example-org", Repository: "example-repo", Branches: branches,
		})
		if err == nil {
			t.Fatal("expected an error")
		}
	})
}
