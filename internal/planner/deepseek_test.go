package planner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
)

const fixtureKey = "fixture-secret"

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	return f(r)
}

func fakeDeepSeek(t *testing.T, f roundTripFunc) *DeepSeek {
	t.Helper()
	t.Setenv("DEEPSEEK_API_KEY", fixtureKey)
	d, err := NewDeepSeek(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if d.transport.(*http.Transport).Proxy != nil {
		t.Fatal("unexpected proxy configuration")
	}
	d.transport = f
	return d
}

func completion(plan string) string {
	return fmt.Sprintf(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":%q}}]}`, plan)
}

func TestDeepSeekPlan(t *testing.T) {
	t.Setenv("DEEPSEEK_BASE_URL", "https://example.invalid")
	d := fakeDeepSeek(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != "https://api.deepseek.com/chat/completions" ||
			r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Authorization") != "Bearer "+fixtureKey {
			t.Fatal("incorrect endpoint, method or headers")
		}
		body, err := io.ReadAll(r.Body)
		var request struct {
			Model          string
			Stream         *bool
			MaxTokens      int                   `json:"max_tokens"`
			ResponseFormat struct{ Type string } `json:"response_format"`
			Thinking       struct{ Type string }
			Messages       []message
			Tools          json.RawMessage
		}
		if err != nil || strings.Contains(string(body), fixtureKey) || json.Unmarshal(body, &request) != nil ||
			request.Model != "deepseek-flash" || request.Stream == nil || *request.Stream ||
			request.MaxTokens != 2048 || request.ResponseFormat.Type != "json_object" || request.Thinking.Type != "disabled" ||
			len(request.Tools) != 0 || len(request.Messages) != 2 || request.Messages[0].Role != "system" ||
			!strings.Contains(request.Messages[0].Content, "JSON") || request.Messages[1].Role != "user" ||
			request.Messages[1].Content != `{"task":"Add greeting","context":"Selected only"}` {
			t.Fatal("unexpected DeepSeek payload")
		}
		bodyText := completion(`{"summary":" Greet users ","acceptance":[" Say hello "]}`)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(bodyText))}, nil
	})
	plan, err := d.PlanWithContext(t.Context(), workflow.Task{Description: "Add greeting"}, "Selected only")
	if err != nil || plan.Summary != "Greet users" || len(plan.Acceptance) != 1 || plan.Acceptance[0] != "Say hello" {
		t.Fatalf("unexpected plan: %+v (%v)", plan, err)
	}
}

func TestDeepSeekRejectsUnsafeInputs(t *testing.T) {
	for _, key := range []string{"", " ", fixtureKey + "\ninvalid"} {
		t.Setenv("DEEPSEEK_API_KEY", key)
		if _, err := NewDeepSeek(time.Second); err == nil || strings.Contains(err.Error(), fixtureKey) {
			t.Fatal("missing or invalid key should fail privately")
		}
	}
	d := fakeDeepSeek(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected request")
		return nil, nil
	})
	for _, timeout := range []time.Duration{0, 11 * time.Minute} {
		if _, err := NewDeepSeek(timeout); err == nil {
			t.Fatal("invalid timeout accepted")
		}
	}
	for _, tc := range []struct{ task, selected string }{
		{"", ""}, {"task", "\xff"}, {"task", strings.Repeat("x", MaxContextBytes+1)},
		{strings.Repeat("x", MaxTaskBytes+1), ""}, {fixtureKey, ""}, {"task", "key: " + fixtureKey},
	} {
		if _, err := d.PlanWithContext(t.Context(), workflow.Task{Description: tc.task}, tc.selected); err == nil || strings.Contains(err.Error(), fixtureKey) {
			t.Fatal("invalid planning input should fail privately")
		}
	}
}

func TestDeepSeekRejectsResponses(t *testing.T) {
	good := completion(`{"summary":"ok","acceptance":["check"]}`)
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"redirect", 307, good},
		{"unauthorized", 401, fixtureKey},
		{"malformed", 200, fixtureKey},
		{"oversized", 200, good + strings.Repeat(" ", maxResponseBytes)},
		{"invalid UTF-8", 200, strings.Replace(good, "ok", "\xff", 1)},
		{"truncated", 200, strings.Replace(good, "stop", "length", 1)},
		{"wrong role", 200, strings.Replace(good, "assistant", "user", 1)},
		{"tools", 200, strings.Replace(good, `"role"`, `"tool_calls":[{}],"role"`, 1)},
		{"error", 200, `{"error":"` + fixtureKey + `",` + good[1:]},
		{"many choices", 200, strings.Replace(good, `"choices":[`, `"choices":[{},`, 1)},
		{"invalid plan", 200, completion(`{"summary":"ok","summary":"again","acceptance":["check"]}`)},
		{"echoed key", 200, completion(`{"summary":"ok","acceptance":["fixture-\u0073ecret"]}`)},
		{"body read failure", 200, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			d := fakeDeepSeek(t, func(*http.Request) (*http.Response, error) {
				calls++
				var body io.Reader = strings.NewReader(tc.body)
				if tc.body == "" {
					body = iotest.ErrReader(errors.New(fixtureKey))
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {"https://example.invalid/" + fixtureKey}}, Body: io.NopCloser(body)}, nil
			})
			plan, err := d.Plan(t.Context(), workflow.Task{Description: "task"})
			if err == nil || strings.Contains(err.Error(), fixtureKey) || plan.Summary != "" || len(plan.Acceptance) > 0 || calls != 1 {
				t.Fatalf("expected one request and a private failure, got %d requests, plan=%+v, err=%v", calls, plan, err)
			}
		})
	}
}

func TestDeepSeekTransportFailures(t *testing.T) {
	task := workflow.Task{Description: "task"}
	d := fakeDeepSeek(t, func(*http.Request) (*http.Response, error) {
		return nil, errors.New(fixtureKey)
	})
	if _, err := d.Plan(t.Context(), task); err == nil || strings.Contains(err.Error(), fixtureKey) {
		t.Fatal("transport errors should fail privately")
	}
	d.transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, errors.New(fixtureKey)
	})
	d.timeout = 20 * time.Millisecond
	if _, err := d.Plan(t.Context(), task); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.Plan(ctx, task); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
}
