package planner

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
)

func server(t *testing.T, h http.HandlerFunc, timeout time.Duration) (*Ollama, *httptest.Server) {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	p, err := NewOllama("example:small", s.Listener.Addr().(*net.TCPAddr).Port, timeout)
	if err != nil {
		t.Fatal(err)
	}
	return p, s
}

func reply(w http.ResponseWriter, content string) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"done": true, "done_reason": "stop",
		"message":           map[string]string{"role": "assistant", "content": content},
		"prompt_eval_count": 10,
	})
}

func TestOllamaPlan(t *testing.T) {
	p, _ := server(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string
			Stream   bool
			Format   json.RawMessage
			Messages []message
			Tools    json.RawMessage
		}
		err := json.NewDecoder(r.Body).Decode(&body)
		if r.Method != "POST" || r.URL.Path != "/api/chat" || r.Header.Get("Content-Type") != "application/json" ||
			r.Header.Get("Authorization") != "" || err != nil || body.Model != "example:small" || body.Stream ||
			len(body.Format) == 0 || len(body.Tools) != 0 || len(body.Messages) != 2 ||
			body.Messages[0].Role != "system" || body.Messages[1].Content != `{"task":"Add a greeting","context":"fixture only"}` {
			t.Errorf("unexpected request: %s %s %+v (%v)", r.Method, r.URL.Path, body, err)
		}
		reply(w, `{"summary":"Add a greeting.","acceptance":["Go tests pass."]}`)
	}, time.Second)
	plan, err := p.PlanWithContext(context.Background(), workflow.Task{Description: "Add a greeting"}, "fixture only")
	if err != nil || plan.Summary != "Add a greeting." || len(plan.Acceptance) != 1 {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
}

func TestRejectPlan(t *testing.T) {
	for _, bad := range []string{
		`{"summary":"ok","acceptance":[]}`,
		`{"summary":" ","acceptance":["ok"]}`,
		`{"summary":"ok","acceptance":["ok"],"execute":["date"]}`,
		`{"summary":"ok","summary":"different","acceptance":["ok"]}`,
		`{"Summary":"ok","acceptance":["ok"]}`,
		`{"summary":"ok","acceptance":["ok"]}{}`,
		`{"summary":"\u001b[1m bad","acceptance":["ok"]}`,
		`{"summary":"ok","acceptance":[null]}`,
		`{"summary":"ok","acceptance":["` + strings.Repeat("x", maxCheckChars+1) + `"]}`,
	} {
		if plan, err := decodePlan(bad); err == nil || plan.Summary != "" {
			t.Fatalf("accepted invalid plan %q: %+v %v", bad, plan, err)
		}
	}
}

func TestResponseFailures(t *testing.T) {
	for _, tc := range []struct{ name, body, contains string }{
		{"oversized", strings.Repeat(" ", maxResponseBytes+1), "exceeds"},
		{"incomplete", `{"done":false,"done_reason":"stop","message":{"role":"assistant"}}`, "complete"},
		{"truncated", `{"done":true,"done_reason":"length","message":{"role":"assistant"}}`, "complete"},
		{"tool call", `{"done":true,"done_reason":"stop","message":{"role":"assistant","tool_calls":[{}]}}`, "complete"},
		{"body with error", `{"error":"secret text from server"}`, "complete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := server(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(tc.body)) }, time.Second)
			_, err := p.Plan(context.Background(), workflow.Task{Description: "t"})
			if err == nil || !strings.Contains(err.Error(), tc.contains) || strings.Contains(err.Error(), "secret text") {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestLoopbackRedirectAndTimeout(t *testing.T) {
	var received atomic.Int32
	_, target := server(t, func(w http.ResponseWriter, r *http.Request) { received.Add(1) }, time.Second)
	t.Setenv("HTTP_PROXY", target.URL)
	t.Setenv("HTTPS_PROXY", target.URL)
	t.Setenv("ALL_PROXY", target.URL)
	t.Setenv("OLLAMA_HOST", target.URL)
	p, _ := server(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}, time.Second)
	task := workflow.Task{Description: "t"}
	_, err := p.Plan(context.Background(), task)
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(http.StatusTemporaryRedirect)) || received.Load() != 0 {
		t.Fatalf("redirect escaped: err=%v calls=%d", err, received.Load())
	}
	unblock := make(chan struct{})
	waiter, _ := server(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-unblock:
		}
	}, 20*time.Millisecond)
	defer close(unblock)
	if _, err := waiter.Plan(context.Background(), task); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout = %v", err)
	}
	if _, err := p.PlanWithContext(context.Background(), task, strings.Repeat("x", MaxContextBytes+1)); err == nil {
		t.Fatal("oversized input accepted")
	}
	if _, err := NewOllama("example:cloud", 11434, time.Second); err == nil {
		t.Fatal("cloud model accepted")
	}
}
