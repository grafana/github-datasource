package projects

import (
	"testing"

	"github.com/grafana/github-datasource/pkg/models"
	"github.com/stretchr/testify/assert"
)

func TestOrFiltersShouldMatchOne(t *testing.T) {
	values := map[string]any{
		"foo": "bar",
	}
	filter1 := models.Filter{
		Key:         "foo",
		Value:       "bar",
		Conjunction: "or",
		OP:          "=",
	}
	filter2 := models.Filter{
		Key:         "foo",
		Value:       "baz",
		Conjunction: "or",
		OP:          "=",
	}
	match := filter(values, []models.Filter{filter1, filter2})
	assert.True(t, match)
}

func TestAndFiltersShouldMatchAll(t *testing.T) {
	values := map[string]any{
		"foo": "bar",
	}
	filter1 := models.Filter{
		Key:         "foo",
		Value:       "bar",
		Conjunction: "and",
		OP:          "=",
	}
	filter2 := models.Filter{
		Key:         "foo",
		Value:       "baz",
		Conjunction: "and",
		OP:          "=",
	}
	match := filter(values, []models.Filter{filter1, filter2})
	assert.False(t, match)
}

func TestNilStringFilter(t *testing.T) {
	var milestone *string
	values := map[string]any{"Milestone": milestone}
	for _, op := range []string{"=", ">", "<", ">=", "<=", "~"} {
		match := filter(values, []models.Filter{{Key: "Milestone", Value: "v1", OP: op}})
		assert.False(t, match, "op %s", op)
	}
	assert.True(t, filter(values, []models.Filter{{Key: "Milestone", Value: "v1", OP: "!="}}))
}

func TestProjectItemsFramesWithNilMilestoneFilter(t *testing.T) {
	p := ProjectItemsWithFields{
		Items:   []ProjectItem{{ID: "1"}},
		Filters: []models.Filter{{Key: "Milestone", OP: "=", Value: "v1"}},
	}
	assert.NotPanics(t, func() { p.Frames() })
}
