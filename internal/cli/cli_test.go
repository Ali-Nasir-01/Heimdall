package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
)

func TestInitKeepsExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "heimdall.yaml")
	var out, stderr bytes.Buffer
	c := context.Background()
	if got := Main(c, []string{"init", "--config", path}, &out, &stderr); got != 0 {
		t.Fatalf("exit %d: %s", got, &stderr)
	}
	before, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if got := Main(c, []string{"init", "--config", path}, &out, &stderr); got == 0 {
		t.Fatal("overwrote config")
	}
	after, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("existing config changed")
	}
	if got := Main(c, []string{"config", "validate", "--config", path}, &out, &stderr); got != 0 {
		t.Fatalf("exit %d: %s", got, &stderr)
	}
}

func TestDryRunDoesNotNeedTools(t *testing.T) {
	t.Setenv("PATH", "")
	t.Chdir(t.TempDir())
	var out, stderr bytes.Buffer
	if got := Main(context.Background(), []string{"run", "greet", "--dry-run", "--json"}, &out, &stderr); got != 0 {
		t.Fatalf("exit %d: %s", got, &stderr)
	}
	var r map[string]any
	if e := json.Unmarshal(out.Bytes(), &r); e != nil || r["dry_run"] != true || r["demo"] != true {
		t.Fatalf("output: %s (%v)", &out, e)
	}
	files, e := os.ReadDir(".")
	if e != nil || len(files) != 0 {
		t.Fatalf("dry run left files: %v (%v)", files, e)
	}
}

func TestOfflineDemo(t *testing.T) {
	t.Chdir(t.TempDir())
	var out, stderr bytes.Buffer
	got := Main(context.Background(), []string{"run", "Create a hello world function", "--json"}, &out, &stderr)
	var r workflow.Result
	if e := json.Unmarshal(out.Bytes(), &r); e != nil {
		t.Fatalf("exit %d; output %s; stderr %s", got, &out, &stderr)
	}
	if r.Workspace != "" {
		t.Cleanup(func() {
			if e := os.RemoveAll(r.Workspace); e != nil {
				t.Error(e)
			}
		})
	}
	if got != 0 {
		t.Fatalf("exit %d: %s", got, &stderr)
	}
	expected := []workflow.State{workflow.Pending, workflow.Planning, workflow.Implementing, workflow.Verifying, workflow.Reviewing, workflow.ChangesRequested, workflow.Implementing, workflow.Verifying, workflow.Reviewing, workflow.Completed}
	if !reflect.DeepEqual(r.History, expected) || !r.Demo || r.ReviewRetries != 1 || r.VerificationRetries != 0 {
		t.Fatalf("unexpected result: %+v", r)
	}
	if !strings.Contains(r.Diff, "new file mode") || !strings.Contains(r.Diff, "+// Hello returns a friendly greeting.") {
		t.Fatalf("expected final diff, got %s", r.Diff)
	}
	if _, e := os.Stat(filepath.Join(r.Workspace, "hello.go")); e != nil {
		t.Fatal(e)
	}
	files, e := os.ReadDir(".")
	if e != nil || len(files) != 0 {
		t.Fatalf("real workspace changed: %v (%v)", files, e)
	}
}
