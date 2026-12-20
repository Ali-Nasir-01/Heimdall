package worker

import (
	"encoding/json"
	"strings"
	"testing"
)

const initial = "package greeting\n"

func encodePatch(t *testing.T, path, before, after string) string {
	t.Helper()
	data, err := json.Marshal(replacement{Path: path, Before: before, After: after})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCandidateRejectsAmbiguousAndUnsafeEdits(t *testing.T) {
	after := sourceFor("Hello, world!")
	valid := encodePatch(t, target, initial, after)
	for _, path := range []string{"../greeting.go", "./greeting.go", "/greeting.go", `..\greeting.go`, ".git/config", "Greeting.go", "greeting.go\x00", "greeting_test.go", "go.mod", "new.go"} {
		if _, err := candidate(strings.NewReader(encodePatch(t, path, initial, after)), initial); err == nil {
			t.Errorf("accepted path %q", path)
		}
	}
	for _, change := range []string{"", initial, "GIT binary patch\n", after + "func init() {}\n", after + "//go:generate touch marker\n", sourceFor("bad\ntext"), sourceFor(strings.Repeat("a", 65)), sourceFor("x\x00"), sourceFor(`x" + unsafe() + "`)} {
		if _, err := candidate(strings.NewReader(encodePatch(t, target, initial, change)), initial); err == nil {
			t.Errorf("accepted source %q", change)
		}
	}
	for name, patch := range map[string]string{
		"stale":         encodePatch(t, target, "stale", after),
		"raw diff":      "diff --git a/greeting.go b/greeting.go\n",
		"truncated":     valid[:len(valid)-1],
		"trailing":      valid + "{}",
		"null":          `{"path":null}`,
		"multiple":      "[" + valid + "," + valid + "]",
		"duplicate":     `{"p\u0061th":"greeting.go",` + valid[1:],
		"verdict":       `{"verification":"passed",` + valid[1:],
		"mode":          `{"mode":"100755",` + valid[1:],
		"wrong case":    strings.Replace(valid, "path", "Path", 1),
		"invalid UTF-8": valid + "\xff",
		"oversized":     valid + strings.Repeat(" ", maxPatchBytes+1-len(valid)),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := candidate(strings.NewReader(patch), initial); err == nil || got != "" {
				t.Fatalf("unsafe response returned %q, %v", got, err)
			}
		})
	}
}

func TestSelectionLimits(t *testing.T) {
	for _, task := range []string{" ", "\xff", strings.Repeat("x", maxTaskBytes+1)} {
		if err := validateSelection(task, []string{target}); err == nil {
			t.Fatal("accepted invalid task")
		}
	}
	for _, files := range [][]string{nil, {"greeting_test.go"}, {target, target}, {target, "go.mod"}, {target, "../secret"}, {target, ".git/config"}, {target, "greeting_test.go", "greeting_test.go"}} {
		if err := validateSelection("task", files); err == nil {
			t.Fatalf("accepted %q", files)
		}
	}
	if err := validateSelection(strings.Repeat("x", maxTaskBytes), []string{target, "greeting_test.go"}); err != nil {
		t.Fatal(err)
	}
}
