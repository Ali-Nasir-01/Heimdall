package cli

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPlanCommand(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"done":true,"done_reason":"stop","message":{"role":"assistant","content":"{\"summary\":\"Plan a greeting\",\"acceptance\":[\"Return hello\"]}"}}`)
	}))
	defer s.Close()
	t.Chdir(t.TempDir())
	t.Setenv("PATH", "")
	var out, stderr bytes.Buffer
	port := strconv.Itoa(s.Listener.Addr().(*net.TCPAddr).Port)
	if got := Main(context.Background(), []string{"plan", "Add a greeting", "--local-model", "fixture:small", "--port", port, "--json"}, &out, &stderr); got != 0 || !strings.Contains(out.String(), "Return hello") || calls.Load() != 1 {
		t.Fatalf("exit=%d out=%s stderr=%s calls=%d", got, &out, &stderr, calls.Load())
	}
	out.Reset()
	c := root(&out, &stderr)
	c.SetIn(strings.NewReader(strings.Repeat("x", 8193)))
	c.SetArgs([]string{"plan", "Add a greeting", "--context-stdin", "--local-model", "fixture:small", "--port", port})
	if err := c.Execute(); err == nil || !strings.Contains(err.Error(), "exceeds") || calls.Load() != 1 {
		t.Fatalf("oversized context: err=%v calls=%d", err, calls.Load())
	}
	entries, err := os.ReadDir(".")
	if err != nil || len(entries) != 0 {
		t.Fatalf("planner wrote a file: %v %v", entries, err)
	}
}
