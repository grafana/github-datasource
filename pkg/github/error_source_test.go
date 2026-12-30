package github

import (
	"context"
	"errors"
	"testing"

	googlegithub "github.com/google/go-github/v94/github"
	"github.com/grafana/github-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/stretchr/testify/require"
)

// failingRESTClient returns the same error from every REST list call, as the
// real client does after addErrorSourceToError has tagged it.
type failingRESTClient struct {
	models.Client
	err error
}

func (c *failingRESTClient) ListWorkflows(context.Context, string, string, *googlegithub.ListOptions) (*googlegithub.Workflows, *googlegithub.Response, error) {
	return nil, nil, c.err
}

func (c *failingRESTClient) ListDeployments(context.Context, string, string, *googlegithub.DeploymentsListOptions) ([]*googlegithub.Deployment, *googlegithub.Response, error) {
	return nil, nil, c.err
}

// The handlers add context to client errors. They must keep the error source the
// client set, or user errors such as a missing repository count as plugin errors.
func TestRESTHandlersKeepDownstreamErrorSource(t *testing.T) {
	clientErrors := map[string]error{
		"404 for a missing repository": backend.DownstreamError(errors.New("GET https://api.github.com/repos/o/r/actions/workflows: 404 Not Found []")),
		"cancelled request":            backend.DownstreamError(context.Canceled),
	}

	for name, clientErr := range clientErrors {
		client := &failingRESTClient{err: clientErr}

		t.Run("workflows: "+name, func(t *testing.T) {
			_, err := GetWorkflows(context.Background(), client, models.ListWorkflowsOptions{Owner: "o", Repository: "r"}, backend.TimeRange{})
			require.Error(t, err)
			require.True(t, backend.IsDownstreamError(err), "error source lost: %v", err)
		})

		t.Run("deployments: "+name, func(t *testing.T) {
			_, err := GetAllDeployments(context.Background(), client, models.ListDeploymentsOptions{Owner: "o", Repository: "r"})
			require.Error(t, err)
			require.True(t, backend.IsDownstreamError(err), "error source lost: %v", err)
		})
	}
}
