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
	framer, err := s.Datasource.HandleTeamMembersQuery(ctx, query, q)
	if err != nil {
		return teamMembersErrorResponse(err)
	}
	return dfutil.FrameResponse(framer)
}

func teamMembersErrorResponse(err error) backend.DataResponse {
	response := dfutil.FrameResponseWithError(nil, err)
	// Keep the response shape stable when GitHub rejects the request (for
	// example, when an installation token cannot be refreshed). Some Grafana
	// versions fail while rendering an error response with no frames.
	response.Frames = TeamMembers{}.Frames()
	return response
}

// HandleTeamMembers handles queries for GitHub organization team members.
func (s *QueryHandler) HandleTeamMembers(ctx context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	return &backend.QueryDataResponse{Responses: processQueries(ctx, req, s.handleTeamMembersQuery)}, nil
}
