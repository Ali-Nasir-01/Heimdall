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

	"github.com/Ali-Nasir-01/Heimdall/internal/config"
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
	path := filepath.Join(t.TempDir(), "heimdall.yaml")
	if err := os.WriteFile(path, append(config.DefaultBytes(), []byte("backends:\n  planner: mock-readonly\n  reviewer: mock-readonly\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	got := Main(context.Background(), []string{"run", "Create a hello world function", "--config", path, "--json"}, &out, &stderr)
	var r struct {
		workflow.Result
		Backends map[string]string `json:"backends"`
	}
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
	if !reflect.DeepEqual(r.Backends, map[string]string{"planner": "mock-readonly", "implementer": "mock", "reviewer": "mock-readonly"}) {
		t.Fatalf("unexpected backend assignments: %v", r.Backends)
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

func TestOfflineRoutingPreflight(t *testing.T) {
	t.Setenv("PATH", "")
	path := filepath.Join(t.TempDir(), "heimdall.yaml")
	for _, tc := range []struct {
		roles, want string
		success     bool
	}{
		{"  planner: mock-readonly\n  reviewer: mock-readonly\n", `"backends":{"planner":"mock-readonly","implementer":"mock","reviewer":"mock-readonly"}`, true},
		{"  implementer: mock-readonly\n", "does not support this role", false},
		{"  reviewer: unregistered\n", "unknown offline backend", false},
	} {
		if err := os.WriteFile(path, append(config.DefaultBytes(), []byte("backends:\n"+tc.roles)...), 0600); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		args := []string{"run", "greet", "--config", path, "--json"}
		if tc.success {
			args = append(args, "--dry-run")
		}
		got := Main(context.Background(), args, &out, &stderr)
		if (got == 0) != tc.success || !strings.Contains(out.String()+stderr.String(), tc.want) {
			t.Fatalf("exit %d; stdout=%s stderr=%s", got, &out, &stderr)
		}
	}
}
