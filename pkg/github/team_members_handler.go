package github

import (
	"context"

	"github.com/grafana/github-datasource/pkg/dfutil"
	"github.com/grafana/github-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func (s *QueryHandler) handleTeamMembersQuery(ctx context.Context, q backend.DataQuery) backend.DataResponse {
	query := &models.TeamMembersQuery{}
	if err := UnmarshalQuery(q.JSON, query); err != nil {
		return *err
	}
	return dfutil.FrameResponseWithError(s.Datasource.HandleTeamMembersQuery(ctx, query, q))
}

// HandleTeamMembers handles queries for GitHub organization team members.
func (s *QueryHandler) HandleTeamMembers(ctx context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	return &backend.QueryDataResponse{Responses: processQueries(ctx, req, s.handleTeamMembersQuery)}, nil
}
