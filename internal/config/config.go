package config

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/Ali-Nasir-01/Heimdall/internal/routing"
	"go.yaml.in/yaml/v3"
)

//go:embed default.yaml
var defaults []byte

func DefaultBytes() []byte { return bytes.Clone(defaults) }

type Config struct {
	Backends routing.Selection `yaml:"backends"`
	Version  string            `yaml:"version"`
	Workflow struct {
		Timeout                time.Duration `yaml:"timeout"`
		MaxReviewRetries       int           `yaml:"max_review_retries"`
		MaxVerificationRetries int           `yaml:"max_verification_retries"`
	} `yaml:"workflow"`
	Verification struct {
		Commands [][]string `yaml:"commands"`
	} `yaml:"verification"`
	Logging struct {
		Format string `yaml:"format"`
	} `yaml:"logging"`
}

func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config %q: %w", path, err)
	}
	defer f.Close()
	const limit = 64 << 10
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return Config{}, err
	}
	if len(b) > limit {
		return Config{}, fmt.Errorf("config exceeds %d bytes", limit)
	}
	return Parse(b)
}

func Parse(b []byte) (Config, error) {
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	var c Config
	if err := d.Decode(&c); err != nil {
		return c, fmt.Errorf("decode config: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return c, fmt.Errorf("config must contain exactly one YAML document")
	}
	if c.Version != "1" {
		return c, fmt.Errorf("version must be 1")
	}
	if c.Workflow.Timeout <= 0 || c.Workflow.Timeout > 10*time.Minute {
		return c, fmt.Errorf("workflow.timeout must be > 0 and <= 10m")
	}
	if c.Workflow.MaxReviewRetries < 0 || c.Workflow.MaxReviewRetries > 5 || c.Workflow.MaxVerificationRetries < 0 || c.Workflow.MaxVerificationRetries > 5 {
		return c, fmt.Errorf("workflow retry limits must be between 0 and 5")
	}
	if c.Logging.Format != "text" && c.Logging.Format != "json" {
		return c, fmt.Errorf("logging.format must be text or json")
	}
	if len(c.Verification.Commands) < 1 || len(c.Verification.Commands) > 2 {
		return c, fmt.Errorf("verification.commands must contain go test ./... and may include go vet ./...")
	}
	haveTest, haveVet := false, false
	for _, cmd := range c.Verification.Commands {
		switch {
		case slices.Equal(cmd, []string{"go", "test", "./..."}) && !haveTest:
			haveTest = true
		case slices.Equal(cmd, []string{"go", "vet", "./..."}) && !haveVet:
			haveVet = true
		default:
			return c, fmt.Errorf("verification commands must be distinct and use only [go, test, ./...] or [go, vet, ./...]")
		}
	}
	if !haveTest {
		return c, fmt.Errorf("verification.commands requires [go, test, ./...]")
	}
	return c, nil
}
