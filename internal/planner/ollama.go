package planner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
)

var modelName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/-]{0,127}(:[a-zA-Z0-9][a-zA-Z0-9._-]{0,63})?$`)

type Ollama struct {
	model  string
	url    string
	client *http.Client
}

// NewOllama connects only to a numeric IPv4 loopback address, regardless of any
// proxy or Ollama host settings in the environment. Users must trust the daemon
// at that address and start it with its cloud features disabled.
func NewOllama(model string, port int, timeout time.Duration) (*Ollama, error) {
	if !modelName.MatchString(model) || strings.Contains(strings.ToLower(model), "cloud") {
		return nil, errors.New("provide an installed local Ollama model name (cloud-tagged names are not accepted)")
	}
	if port < 1 || port > 65535 {
		return nil, errors.New("Ollama port must be between 1 and 65535")
	}
	if err := validateTimeout(timeout); err != nil {
		return nil, err
	}
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	transport := &http.Transport{
		// No proxy, no DNS, no reused connection to a previous daemon.
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp4", address)
		},
	}
	return &Ollama{
		model: model, url: "http://" + address + "/api/chat",
		client: &http.Client{Transport: transport, Timeout: timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (o *Ollama) Plan(ctx context.Context, task workflow.Task) (workflow.Plan, error) {
	return o.PlanWithContext(ctx, task, "")
}

// PlanWithContext sends the task and explicitly provided text only. It does not
// discover a checkout, load files, register model tools, or execute the plan.
func (o *Ollama) PlanWithContext(ctx context.Context, task workflow.Task, selectedContext string) (workflow.Plan, error) {
	var plan workflow.Plan
	messages, err := planMessages(task, selectedContext)
	if err != nil {
		return plan, err
	}
	payload, err := json.Marshal(struct {
		Model    string          `json:"model"`
		Messages []message       `json:"messages"`
		Format   json.RawMessage `json:"format"`
		Stream   bool            `json:"stream"`
		Options  map[string]int  `json:"options"`
	}{
		Model: o.model, Format: planSchema,
		Messages: messages,
		Options:  map[string]int{"num_predict": 1024, "temperature": 0},
	})
	if err != nil {
		return plan, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(payload))
	if err != nil {
		return plan, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.client.Do(req)
	if err != nil {
		return plan, fmt.Errorf("contact local Ollama: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return plan, fmt.Errorf("local Ollama returned HTTP %d; check that the selected model is installed and the server has cloud features disabled", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return plan, fmt.Errorf("read local Ollama response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return plan, errors.New("local Ollama response exceeds 128 KiB")
	}
	var envelope struct {
		Done       bool    `json:"done"`
		DoneReason string  `json:"done_reason"`
		Message    message `json:"message"`
		Error      string  `json:"error"`
	}
	if !utf8.Valid(body) || json.Unmarshal(body, &envelope) != nil || envelope.Error != "" ||
		!envelope.Done || envelope.DoneReason != "stop" || envelope.Message.Role != "assistant" ||
		len(envelope.Message.ToolCalls) > 0 {
		return plan, errors.New("local Ollama did not return a complete plain assistant response")
	}
	return decodePlan(envelope.Message.Content)
}

var _ workflow.Planner = (*Ollama)(nil)
