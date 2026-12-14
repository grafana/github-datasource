package github

import (
	"testing"

	googlegithub "github.com/google/go-github/v84/github"
	"github.com/stretchr/testify/require"
)

func TestWorkflowRunsWarnsAtSearchLimit(t *testing.T) {
	runs := make(WorkflowRunsWrapper, workflowRunsSearchLimit)
	for i := range runs {
		runs[i] = &googlegithub.WorkflowRun{RunNumber: googlegithub.Ptr(i)}
	}
	require.Empty(t, runs[1:].Frames()[0].Meta.Notices)
	require.Len(t, runs.Frames()[0].Meta.Notices, 1)
}
