package github

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/grafana/github-datasource/pkg/models"
	"github.com/shurcooL/githubv4"
)

type scriptedTeamMembersClient struct {
	models.Client
	responses []func(*QueryListTeamMembers, map[string]interface{}) error
	calls     int
}

func (c *scriptedTeamMembersClient) Query(_ context.Context, query interface{}, variables map[string]interface{}) error {
	if c.calls >= len(c.responses) {
		return errors.New("unexpected GraphQL request")
	}
	response := c.responses[c.calls]
	c.calls++
	return response(query.(*QueryListTeamMembers), variables)
}

func TestGetAllTeamMembers(t *testing.T) {
	t.Run("paginates and combines members", func(t *testing.T) {
		client := &scriptedTeamMembersClient{responses: []func(*QueryListTeamMembers, map[string]interface{}) error{
			func(query *QueryListTeamMembers, variables map[string]interface{}) error {
				if variables["organization"] != githubv4.String("grafana") || variables["teamSlug"] != githubv4.String("data-sources") {
					t.Fatalf("unexpected query variables: %#v", variables)
				}
				if variables["cursor"] != (*githubv4.String)(nil) {
					t.Fatalf("first page cursor = %v, want nil", variables["cursor"])
				}
				query.Organization.Team.Members.Nodes = []TeamMember{{Login: "alice"}}
				query.Organization.Team.Members.PageInfo.HasNextPage = true
				query.Organization.Team.Members.PageInfo.EndCursor = "next-page"
				return nil
			},
			func(query *QueryListTeamMembers, variables map[string]interface{}) error {
				cursor, ok := variables["cursor"].(githubv4.String)
				if !ok || string(cursor) != "next-page" {
					t.Fatalf("second page cursor = %#v, want next-page", variables["cursor"])
				}
				query.Organization.Team.Members.Nodes = []TeamMember{{Login: "bob"}}
				return nil
			},
		}}

		members, err := GetAllTeamMembers(context.Background(), client, "grafana", "data-sources")
		if err != nil {
			t.Fatal(err)
		}
		if client.calls != 2 || len(members) != 2 || members[0].Login != "alice" || members[1].Login != "bob" {
			t.Fatalf("calls=%d members=%+v, want two pages with alice and bob", client.calls, members)
		}
	})

	t.Run("returns an error from a later page without partial results", func(t *testing.T) {
		wantErr := errors.New("GitHub request failed")
		client := &scriptedTeamMembersClient{responses: []func(*QueryListTeamMembers, map[string]interface{}) error{
			func(query *QueryListTeamMembers, _ map[string]interface{}) error {
				query.Organization.Team.Members.Nodes = []TeamMember{{Login: "alice"}}
				query.Organization.Team.Members.PageInfo.HasNextPage = true
				query.Organization.Team.Members.PageInfo.EndCursor = "next-page"
				return nil
			},
			func(_ *QueryListTeamMembers, _ map[string]interface{}) error { return wantErr },
		}}

		members, err := GetAllTeamMembers(context.Background(), client, "grafana", "data-sources")
		if !errors.Is(err, wantErr) {
			t.Fatalf("error = %v, want %v", err, wantErr)
		}
		if members != nil {
			t.Fatalf("members = %+v, want nil rather than partial results", members)
		}
	})
}

func TestTeamMembersErrorResponseKeepsEmptyFrame(t *testing.T) {
	response := teamMembersErrorResponse(errors.New("GitHub token refresh failed"))
	if response.Error == nil || !strings.Contains(response.Error.Error(), "GitHub token refresh failed") {
		t.Fatalf("response error = %v, want GitHub token refresh error", response.Error)
	}
	if len(response.Frames) != 1 {
		t.Fatalf("got %d frames, want one empty frame", len(response.Frames))
	}
	frame := response.Frames[0]
	if frame.Name != "team_members" || len(frame.Fields) != 3 {
		t.Fatalf("unexpected frame schema: %+v", frame)
	}
	for _, field := range frame.Fields {
		if field.Len() != 0 {
			t.Errorf("field %q has %d values, want empty", field.Name, field.Len())
		}
	}
}

func TestTeamMembersFrames(t *testing.T) {
	frames := TeamMembers{{Login: "octocat", Name: "The Octocat", URL: "https://github.com/octocat"}}.Frames()
	if len(frames) != 1 {
		t.Fatalf("expected one frame, got %d", len(frames))
	}
	frame := frames[0]
	if frame.Name != "team_members" {
		t.Errorf("unexpected frame name %q", frame.Name)
	}
	if got := frame.Fields[0].At(0); got != "octocat" {
		t.Errorf("unexpected login %v", got)
	}
	if got := frame.Fields[1].At(0); got != "The Octocat" {
		t.Errorf("unexpected name %v", got)
	}
	if got := frame.Fields[2].At(0); got != "https://github.com/octocat" {
		t.Errorf("unexpected URL %v", got)
	}
}
