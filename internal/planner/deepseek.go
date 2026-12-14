package planner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
)

const deepSeekURL = "https://api.deepseek.com/chat/completions"

type DeepSeek struct {
	transport http.RoundTripper
	timeout   time.Duration
	key       string
}

// NewDeepSeek reads the key only after the caller has obtained cloud consent.
func NewDeepSeek(timeout time.Duration) (*DeepSeek, error) {
	if err := validateTimeout(timeout); err != nil {
		return nil, err
	}
	key := os.Getenv("DEEPSEEK_API_KEY")
	if key == "" || strings.IndexFunc(key, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return nil, errors.New("set DEEPSEEK_API_KEY to a valid DeepSeek API key in your environment")
	}
	return &DeepSeek{
		key: key, timeout: timeout,
		transport: &http.Transport{
			DisableKeepAlives:      true,
			DisableCompression:     true,
			MaxResponseHeaderBytes: 32 << 10,
		},
	}, nil
}

func (d *DeepSeek) Plan(ctx context.Context, task workflow.Task) (workflow.Plan, error) {
	return d.PlanWithContext(ctx, task, "")
}

func (d *DeepSeek) PlanWithContext(ctx context.Context, task workflow.Task, selectedContext string) (workflow.Plan, error) {
	var empty workflow.Plan
	messages, err := planMessages(task, selectedContext)
	if err != nil {
		return empty, err
	}
	if strings.Contains(task.Description, d.key) || strings.Contains(selectedContext, d.key) {
		return empty, errors.New("remove the DeepSeek API key from the planning input")
	}
	// JSON mode requires the response shape in the prompt.
	messages[0].Content += " Follow this JSON schema: " + string(planSchema)
	payload, err := json.Marshal(map[string]any{
		"model":           "deepseek-flash",
		"messages":        messages,
		"stream":          false,
		"thinking":        map[string]string{"type": "disabled"},
		"response_format": map[string]string{"type": "json_object"},
		"max_tokens":      2048,
	})
	if err != nil {
		return empty, errors.New("cannot encode DeepSeek request")
	}
	body, err := d.post(ctx, payload)
	if err != nil {
		return empty, err
	}
	return d.decodeResponse(body)
}

func (d *DeepSeek) post(ctx context.Context, payload []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, deepSeekURL, bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("cannot create DeepSeek request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+d.key)

	// A single round trip never follows redirects. Keep transport errors and
	// provider diagnostics private, including malformed headers and bodies.
	resp, err := d.transport.RoundTrip(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("could not contact DeepSeek")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("DeepSeek returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, errors.New("could not read DeepSeek response")
	}
	if len(body) > maxResponseBytes {
		return nil, errors.New("DeepSeek response exceeds 128 KiB")
	}
	return body, nil
}

func (d *DeepSeek) decodeResponse(body []byte) (workflow.Plan, error) {
	var empty workflow.Plan
	var envelope struct {
		Error   json.RawMessage `json:"error"`
		Choices []struct {
			FinishReason string  `json:"finish_reason"`
			Message      message `json:"message"`
		} `json:"choices"`
	}
	if !utf8.Valid(body) || json.Unmarshal(body, &envelope) != nil || len(envelope.Error) != 0 ||
		len(envelope.Choices) != 1 || envelope.Choices[0].FinishReason != "stop" {
		return empty, errors.New("DeepSeek did not return one complete response")
	}
	msg := envelope.Choices[0].Message
	if msg.Role != "assistant" || len(msg.ToolCalls) != 0 {
		return empty, errors.New("expected a plain DeepSeek assistant response")
	}
	plan, err := decodePlan(msg.Content)
	if err != nil {
		return empty, err
	}
	// Check after decoding both layers of JSON, including Unicode escapes.
	if strings.Contains(plan.Summary, d.key) || strings.Contains(strings.Join(plan.Acceptance, "\n"), d.key) {
		return empty, errors.New("DeepSeek returned a credential in the plan")
	}
	return plan, nil
}

var _ workflow.Planner = (*DeepSeek)(nil)
