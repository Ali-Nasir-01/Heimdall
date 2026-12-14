// Package demo is a deterministic, dependency-free Go exercise. It is not an AI agent.
package demo

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
)

type Agent struct{}

func (Agent) Plan(ctx context.Context, t workflow.Task) (workflow.Plan, error) {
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
func (Agent) Review(ctx context.Context, _ workflow.Plan, diff string) (workflow.Decision, error) {
	if err := ctx.Err(); err != nil {
		return workflow.Decision{}, err
	}
	if !strings.Contains(diff, "+// Hello returns a friendly greeting.") {
		return workflow.Decision{Outcome: workflow.RequestChanges, Feedback: "Add a Go doc comment above Hello."}, nil
	}
	return workflow.Decision{Outcome: workflow.Approve}, nil
}
