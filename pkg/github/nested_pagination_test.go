package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grafana/github-datasource/pkg/models"
	"github.com/grafana/github-datasource/pkg/testutil"
	"github.com/shurcooL/githubv4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newPagingClient answers each request with respond, and fails after 10 requests so that an endless loop ends.
func newPagingClient(t *testing.T, respond func(req graphqlRequest) string) (models.Client, *int) {
	t.Helper()
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests > 10 {
			http.Error(w, "too many requests", http.StatusTooManyRequests)
			return
		}
		var req graphqlRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decoding request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"data":%s}`, respond(req))
	}))
	t.Cleanup(server.Close)
	return &graphqlClient{
		TestClient: testutil.NewTestClient(t, nil, nil),
		gql:        githubv4.NewEnterpriseClient(server.URL, server.Client()),
	}, &requests
}

// connectionJSON returns a page with count copies of node. An empty endCursor marks the last page.
func connectionJSON(node string, count int, endCursor string) string {
	nodes := strings.TrimSuffix(strings.Repeat(node+",", count), ",")
	return fmt.Sprintf(`{"nodes":[%s],"pageInfo":{"hasNextPage":%t,"endCursor":%q}}`, nodes, endCursor != "", endCursor)
}

func TestGetAllPullRequestReviewsPagesReviews(t *testing.T) {
	const review = `{"state":"APPROVED"}`
	client, requests := newPagingClient(t, func(req graphqlRequest) string {
		if strings.Contains(req.Query, "node(id: $id)") {
			assert.Equal(t, "PR_big", req.Variables["id"])
			page := connectionJSON(review, 100, "page2")
			if req.Variables["reviewCursor"] == "page2" {
				page = connectionJSON(review, 50, "")
			}
			return fmt.Sprintf(`{"node":{"reviews":%s}}`, page)
		}
		big, small := `"number":1`, `"number":2`
		// The client rejects fields it did not ask for.
		if strings.Contains(req.Query, "{id,number") {
			big, small = `"id":"PR_big",`+big, `"id":"PR_small",`+small
		}
		return fmt.Sprintf(`{"search":{"nodes":[{%s,"reviews":%s},{%s,"reviews":%s}],"pageInfo":{"hasNextPage":false}}}`,
			big, connectionJSON(review, 100, "page1"), small, connectionJSON(review, 2, ""))
	})

	reviews, err := GetAllPullRequestReviews(t.Context(), client, models.ListPullRequestsOptions{Owner: "o", Repository: "r"})
	require.NoError(t, err)
	assert.Equal(t, 3, *requests)
	require.Len(t, reviews, 2)
	assert.Len(t, reviews[0].Reviews, 250)
	assert.Len(t, reviews[1].Reviews, 2)
	assert.Equal(t, 252, reviews.Frames()[0].Rows())
}

func TestGetAllPackagesPagesVersions(t *testing.T) {
	const version = `{"version":"1.0.0"}`
	client, requests := newPagingClient(t, func(req graphqlRequest) string {
		if strings.Contains(req.Query, "node(id: $id)") {
			assert.Equal(t, "P_big", req.Variables["id"])
			page := connectionJSON(version, 100, "page2")
			if req.Variables["versionsCursor"] == "page2" {
				page = connectionJSON(version, 50, "")
			}
			return fmt.Sprintf(`{"node":{"versions":%s}}`, page)
		}
		big, small := `"name":"big"`, `"name":"small"`
		// The client rejects fields it did not ask for.
		if strings.Contains(req.Query, "{id,name") {
			big, small = `"id":"P_big",`+big, `"id":"P_small",`+small
		}
		return fmt.Sprintf(`{"repository":{"packages":{"nodes":[{%s,"versions":%s},{%s,"versions":%s}],"pageInfo":{"hasNextPage":false}}}}`,
			big, connectionJSON(version, 100, "page1"), small, connectionJSON(version, 2, ""))
	})

	packages, err := GetAllPackages(t.Context(), client, models.ListPackagesOptions{
		Owner: "o", Repository: "r", Names: "big,small", PackageType: githubv4.PackageTypeDocker,
	})
	require.NoError(t, err)
	assert.Equal(t, 3, *requests)
	require.Len(t, packages, 2)
	assert.Len(t, packages[0].Versions, 250)
	assert.Len(t, packages[1].Versions, 2)
	assert.Equal(t, 252, packages.Frames()[0].Rows())
}
