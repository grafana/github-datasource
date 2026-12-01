package github

import (
	"testing"
)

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
