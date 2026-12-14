// Package demo is a deterministic, dependency-free Go exercise. It is not an AI agent.
package demo

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Ali-Nasir-01/Heimdall/internal/routing"
	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
)

// Registry contains only offline fixtures. The read-only backend is not
// registered as an implementer and receives no filesystem or subprocess tools.
func Registry() map[string]routing.Backend {
	a := Agent{}
	read := readOnly{}
	return map[string]routing.Backend{
		routing.Mock:         {Planner: a, Implementer: a, Reviewer: a},
		routing.ReadOnlyMock: {Planner: read, Reviewer: read},
	}
}

type Agent struct{ readOnly }
type readOnly struct{}

func (readOnly) Plan(ctx context.Context, t workflow.Task) (workflow.Plan, error) {
	if err := ctx.Err(); err != nil {
		return workflow.Plan{}, err
	}
	if strings.TrimSpace(t.Description) == "" {
		return workflow.Plan{}, fmt.Errorf("task must not be empty")
	}
	return workflow.Plan{Summary: "Run the fixed Go greeting exercise (offline demo)", Acceptance: []string{"Hello() returns Hello, world!", "An exported function has a Go doc comment", "Local Go tests pass"}}, nil
}
func (Agent) Implement(ctx context.Context, _ workflow.Plan, dir, feedback string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	code := "package greeting\n\n"
	if strings.Contains(feedback, "Go doc comment") {
		code += "// Hello returns a friendly greeting.\n"
	}
	code += "func Hello() string { return \"Hello, world!\" }\n"
	return os.WriteFile(filepath.Join(dir, "hello.go"), []byte(code), 0600)
}
func (readOnly) Review(ctx context.Context, input workflow.ReviewInput) (workflow.Decision, error) {
	if err := ctx.Err(); err != nil {
		return workflow.Decision{}, err
	}
	if !strings.Contains(input.Patch, "+// Hello returns a friendly greeting.") {
		return workflow.Decision{Outcome: workflow.RequestChanges, Feedback: "Add a Go doc comment above Hello."}, nil
	}
	return workflow.Decision{Outcome: workflow.Approve}, nil
}
