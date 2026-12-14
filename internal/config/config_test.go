package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfig(t *testing.T) {
	source := string(DefaultBytes())
	tests := []struct{ name, from, to, err string }{
		{"defaults", "", "", ""},
		{"unknown", "version:", "unknown: true\nversion:", "field unknown"},
		{"duplicate", "version:", "version: \"1\"\nversion:", "already defined"},
		{"version", "\"1\"", "\"2\"", "version must"},
		{"timeout", "2m", "0s", "workflow.timeout"},
		{"retries", "max_review_retries: 1", "max_review_retries: 6", "retry limits"},
		{"required test", "[go, test, ./...]", "[go, vet, ./...]", "requires"},
		{"no shell", "[go, test, ./...]", "[sh, -c, echo bad]", "commands must"},
		{"duplicate command", "[go, test, ./...]", "[go, test, ./...]\n    - [go, test, ./...]", "distinct"},
		{"logging", "format: text", "format: yaml", "logging.format"},
		{"multiple documents", "format: text", "format: text\n---\nversion: \"1\"", "exactly one"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := source
			if tc.from != "" {
				b = strings.Replace(b, tc.from, tc.to, 1)
			}
			_, err := Parse([]byte(b))
			if tc.err == "" && err == nil {
				return
			}
			if tc.err == "" || err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("err = %v; want %q", err, tc.err)
			}
		})
	}
}

func TestLoadSizeLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "heimdall.yaml")
	if err := os.WriteFile(path, make([]byte, 65537), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("got %v", err)
	}
}
