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

type fixtureVerifier func(ctx context.Context, checkout, candidate string) error

func hostVerifier(tools local.Tools) fixtureVerifier {
	host := local.GoVerifier{Tools: tools, Commands: [][]string{{"go", "test", target, "greeting_test.go"}}}
	return func(ctx context.Context, checkout, _ string) error {
		return host.Verify(ctx, checkout)
	}
}

type Result struct {
	Verifier      string `json:"verifier"`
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
func Demo(ctx context.Context, task string, files []string, verifier string) (Result, error) {
	if err := validateSelection(task, files); err != nil {
		return Result{}, err
	}
	var tools local.Tools
	var verify fixtureVerifier
	switch verifier {
	case "host":
		discovered, err := local.Discover(ctx)
		if err != nil {
			return Result{}, err
		}
		tools = discovered
		verify = hostVerifier(tools)
	case "docker":
		manager, err := local.DiscoverWorktrees()
		if err != nil {
			return Result{}, err
		}
		tools.Git = manager.Git
		verify = verifyDocker
	default:
		return Result{}, errors.New("choose --verifier host or docker")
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
	result, err := handoff(ctx, manager, checkout, task, files, fakeProvider, verify)
	result.Verifier = verifier
	return result, err
}

func handoff(ctx context.Context, manager local.Worktrees, checkout local.Worktree, task string, files []string, propose provider, verify fixtureVerifier) (Result, error) {
	var result Result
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
	err = verify(ctx, checkout.Path, content)
	if ctx.Err() != nil {
		result.Verification = "interrupted"
		if errors.Is(err, ctx.Err()) {
			return result, err
		}
		return result, errors.Join(ctx.Err(), err)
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
