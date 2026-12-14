package routing

import (
	"context"
	"strings"
	"testing"

	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
)

type fixture string

func (f fixture) Plan(context.Context, workflow.Task) (workflow.Plan, error) {
	return workflow.Plan{Summary: string(f)}, nil
}
func (fixture) Implement(context.Context, workflow.Plan, string, string) error { return nil }
func (fixture) Review(context.Context, workflow.ReviewInput) (workflow.Decision, error) {
	return workflow.Decision{Outcome: workflow.Approve}, nil
}

func TestResolve(t *testing.T) {
	first, second := fixture("first"), fixture("second")
	registry := map[string]Backend{
		Mock:         {Planner: first, Implementer: first, Reviewer: first},
		"second":     {Planner: second, Implementer: second, Reviewer: second},
		ReadOnlyMock: {Planner: second, Reviewer: second},
	}
	for _, tc := range []struct {
		name                    string
		selection               Selection
		plan, implement, review fixture
	}{
		{"defaults", Selection{}, first, first, first},
		{"alternate planner", Selection{Planner: "second"}, second, first, first},
		{"alternate implementer", Selection{Implementer: "second"}, first, second, first},
		{"independent reviewer", Selection{Reviewer: ReadOnlyMock}, first, first, second},
		{"change default and override", Selection{Default: ReadOnlyMock, Implementer: Mock}, second, first, second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, got, err := tc.selection.Resolve(registry)
			if err != nil || got != (Backend{Planner: tc.plan, Implementer: tc.implement, Reviewer: tc.review}) {
				t.Fatalf("resolved = %+v; err = %v", got, err)
			}
		})
	}
	for _, tc := range []struct {
		selection Selection
		want      string
	}{
		{Selection{Default: "unknown"}, "backends.default"},
		{Selection{Planner: "unknown"}, "backends.planner"},
		{Selection{Implementer: ReadOnlyMock}, "does not support this role"},
		{Selection{Reviewer: "unknown"}, "backends.reviewer"},
	} {
		_, got, err := tc.selection.Resolve(registry)
		if err == nil || !strings.Contains(err.Error(), tc.want) || got != (Backend{}) {
			t.Fatalf("resolved = %+v; err = %v; want %s", got, err, tc.want)
		}
	}
}
