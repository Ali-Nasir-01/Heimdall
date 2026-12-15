package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Ali-Nasir-01/Heimdall/internal/local"
)

type brief struct {
	Task  string
	Files map[string]string
}

// The provider receives data only, with no workspace path or command runner.
type provider func(context.Context, brief) (io.Reader, error)

func fakeProvider(ctx context.Context, input brief) (io.Reader, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(replacement{
		Path: target, Before: input.Files[target], After: sourceFor("Hello, world!"),
	})
	return bytes.NewReader(data), err
}

type Result struct {
	CandidateDiff string `json:"candidate_diff"`
	Verification  string `json:"verification"`
}

func validateSelection(task string, files []string) error {
	if len(task) > maxTaskBytes || strings.TrimSpace(task) == "" || !utf8.ValidString(task) {
		return errors.New("provide a nonempty UTF-8 task up to 4 KiB")
	}
	seen := make(map[string]bool)
	for _, name := range files {
		if (name != target && name != "greeting_test.go") || seen[name] {
			return errors.New("select only greeting.go and optional greeting_test.go, each once")
		}
		seen[name] = true
	}
	if !seen[target] {
		return errors.New("select the editable fixture with --file greeting.go")
	}
	return nil
}

// Demo always owns both repositories. The original synthetic fixture, detached
// candidate and scratch indexes share a disposable private parent.
func Demo(ctx context.Context, task string, files []string) (Result, error) {
	if err := validateSelection(task, files); err != nil {
		return Result{}, err
	}
	tools, err := local.Discover(ctx)
	if err != nil {
		return Result{}, err
	}
	root, err := os.MkdirTemp("", "heimdall-worker-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(root)
	source, err := (local.GitWorkspace{Tools: tools, Root: root}).Create(ctx)
	if err != nil {
		return Result{}, err
	}
	manager := local.Worktrees{Git: tools.Git, TempDir: root}
	checkout, err := manager.Create(ctx, source)
	if err != nil {
		return Result{}, err
	}
	return handoff(ctx, tools, checkout, task, files, fakeProvider)
}

func handoff(ctx context.Context, tools local.Tools, checkout local.Worktree, task string, files []string, propose provider) (Result, error) {
	var result Result
	manager := local.Worktrees{Git: tools.Git, TempDir: filepath.Dir(checkout.Path)}
	input := brief{Task: task, Files: make(map[string]string)}
	for _, name := range files {
		text, err := manager.TrackedFile(ctx, checkout.Path, name, maxFileBytes)
		if err != nil {
			return result, err
		}
		input.Files[name] = text
	}
	original := input.Files[target]
	response, err := propose(ctx, input)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil || response == nil {
		return result, errors.New("worker could not produce a candidate")
	}
	content, err := candidate(response, original)
	if err != nil {
		return result, err
	}
	if err := applyCandidate(ctx, manager, checkout, original, content); err != nil {
		return result, err
	}
	diff, err := manager.Diff(ctx, checkout.Path)
	if err != nil {
		return result, err
	}
	if diff == "" {
		return result, errors.New("worker produced an empty diff")
	}
	result.CandidateDiff = diff
	// Test just the two trusted fixture files, regardless of the selected context.
	verifier := local.GoVerifier{Tools: tools, Commands: [][]string{{"go", "test", target, "greeting_test.go"}}}
	err = verifier.Verify(ctx, checkout.Path)
	if ctx.Err() != nil {
		result.Verification = "interrupted"
		return result, ctx.Err()
	}
	if err != nil {
		result.Verification = "failed"
		return result, fmt.Errorf("fixture verification: %w", err)
	}
	result.Verification = "passed"
	return result, nil
}

func applyCandidate(ctx context.Context, manager local.Worktrees, checkout local.Worktree, original, content string) error {
	current, err := manager.TrackedFile(ctx, checkout.Path, target, maxFileBytes)
	if err != nil {
		return err
	}
	if current != original {
		return errors.New("fixture changed during worker handoff")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Replace one directory entry without truncating a linked file.
	staged := filepath.Join(filepath.Dir(checkout.Path), "candidate.go")
	if err := os.WriteFile(staged, []byte(content), 0600); err != nil {
		return err
	}
	return os.Rename(staged, filepath.Join(checkout.Path, target))
}
