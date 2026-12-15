// Package worker demonstrates a bounded coding handoff on a synthetic fixture.
package worker

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"unicode/utf8"
)

const (
	maxTaskBytes  = 4 << 10
	maxFileBytes  = 4 << 10
	maxPatchBytes = 12 << 10
	target        = "greeting.go"
)

// Only the literal's text can vary. Rebuild the trusted fixture source from
// that data before testing. Never compile arbitrary provider output.
var greetingSource = regexp.MustCompile(`^package greeting\n\nfunc Hello\(\) string \{ return "([A-Za-z ,!]{1,64})" \}\n$`)

func sourceFor(greeting string) string {
	return "package greeting\n\nfunc Hello() string { return \"" + greeting + "\" }\n"
}

type replacement struct {
	Path   string `json:"path"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// Decode a single whole-file replacement. Git syntax, multi-file operations,
// extra fields (including provider verdicts), and duplicate keys are invalid.
func candidate(response io.Reader, original string) (string, error) {
	invalid := errors.New("invalid worker replacement for greeting.go")
	data, err := io.ReadAll(io.LimitReader(response, maxPatchBytes+1))
	if err != nil || len(data) > maxPatchBytes || !utf8.Valid(data) {
		return "", invalid
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return "", invalid
	}
	var patch replacement
	fields := map[string]*string{"path": &patch.Path, "before": &patch.Before, "after": &patch.After}
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		field := fields[name]
		if err != nil || !ok || field == nil {
			return "", invalid
		}
		value, err := dec.Token()
		text, ok := value.(string)
		if err != nil || !ok {
			return "", invalid
		}
		*field = text
		delete(fields, name)
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') || len(fields) != 0 {
		return "", invalid
	}
	if _, err := dec.Token(); err != io.EOF || patch.Path != target || patch.Before != original || patch.After == original {
		return "", invalid
	}
	match := greetingSource.FindStringSubmatch(patch.After)
	if match == nil {
		return "", invalid
	}
	return sourceFor(match[1]), nil
}
