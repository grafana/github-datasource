package github

import (
	"context"

	"github.com/grafana/github-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/shurcooL/githubv4"
)

// TeamMember is a member of a GitHub organization team.
type TeamMember struct {
	Login string
	Name  string
	URL   string `graphql:"url"`
}

// TeamMembers is a list of members from a GitHub organization team.
type TeamMembers []TeamMember

// Frames converts the team members to a Grafana data frame.
func (members TeamMembers) Frames() data.Frames {
	frame := data.NewFrame("team_members",
		data.NewField("login", nil, []string{}),
		data.NewField("name", nil, []string{}),
		data.NewField("url", nil, []string{}),
	)
	for _, member := range members {
		frame.AppendRow(member.Login, member.Name, member.URL)
	}
	return data.Frames{frame}
}

type QueryListTeamMembers struct {
	Organization struct {
		Team struct {
			Members struct {
				Nodes    []TeamMember
				PageInfo models.PageInfo
			} `graphql:"members(first: 100, after: $cursor)"`
		} `graphql:"team(slug: $teamSlug)"`
	} `graphql:"organization(login: $organization)"`
}

// GetAllTeamMembers retrieves every visible member of an organization team.
func GetAllTeamMembers(ctx context.Context, client models.Client, organization, teamSlug string) (TeamMembers, error) {
	members := TeamMembers{}
	variables := map[string]interface{}{
		"organization": githubv4.String(organization),
		"teamSlug":     githubv4.String(teamSlug),
		"cursor":       (*githubv4.String)(nil),
	}
	for {
		q := &QueryListTeamMembers{}
		if err := client.Query(ctx, q, variables); err != nil {
			return nil, err
		}
		members = append(members, q.Organization.Team.Members.Nodes...)
		if !q.Organization.Team.Members.PageInfo.HasNextPage {
			break
		}
		variables["cursor"] = q.Organization.Team.Members.PageInfo.EndCursor
	}
	return members, nil
}
