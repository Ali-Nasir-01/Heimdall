package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Ali-Nasir-01/Heimdall/internal/worker"
)

func TestWorkerDemoCommand(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("greeting.go", []byte("private caller data"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"worker-demo", "Implement Hello", "--file", "greeting.go", "--file", "greeting_test.go", "--json"}
	code := Main(t.Context(), args, &out, &stderr)
	var result worker.Result
	if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &result) != nil || result.Verifier != "host" || result.Verification != "passed" ||
		!strings.Contains(result.CandidateDiff, "+func Hello()") || strings.Count(result.CandidateDiff, "diff --git ") != 1 ||
		strings.Contains(result.CandidateDiff, "private caller data") {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, &out, &stderr)
	}
	t.Setenv("PATH", "")
	for _, files := range [][]string{nil, {"--file", "../greeting.go"}, {"--file", "greeting_test.go"}} {
		out.Reset()
		stderr.Reset()
		code = Main(t.Context(), append([]string{"worker-demo", "Implement Hello"}, files...), &out, &stderr)
		if code == 0 || out.Len() != 0 || !strings.Contains(stderr.String(), "select") {
			t.Fatalf("exit=%d stdout=%s stderr=%s", code, &out, &stderr)
		}
	}
	data, err := os.ReadFile("greeting.go")
	if err != nil || string(data) != "private caller data" {
		t.Fatalf("caller changed: %q %v", data, err)
	}
}

func TestWorkerRejectsUnknownVerifier(t *testing.T) {
	t.Setenv("PATH", "")
	var out, stderr bytes.Buffer
	code := Main(t.Context(), []string{"worker-demo", "Implement Hello", "--file", "greeting.go", "--verifier", "unknown"}, &out, &stderr)
	if code == 0 || out.Len() != 0 || !strings.Contains(stderr.String(), "--verifier") {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, &out, &stderr)
	}
}
