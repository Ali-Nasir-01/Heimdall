// Package local runs trusted Go and Git executables without a shell.
package local

import (
	"bytes"
	"context"
	"fmt"
	"go/version"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const outputLimit = 256 << 10

type bounded struct {
	bytes.Buffer
	truncated bool
}

func (b *bounded) Write(p []byte) (int, error) {
	take := min(len(p), outputLimit-b.Len())
	_, _ = b.Buffer.Write(p[:take])
	b.truncated = b.truncated || take < len(p)
	return len(p), nil
}

type Tools struct{ Go, Git string }

func Discover(ctx context.Context) (Tools, error) {
	git, e := exec.LookPath("git")
	if e != nil {
		return Tools{}, fmt.Errorf("Git is required: %w", e)
	}
	goBin, e := exec.LookPath("go")
	if e != nil {
		return Tools{}, fmt.Errorf("Go is required: %w", e)
	}
	tools := Tools{Go: goBin, Git: git}
	for _, tool := range []struct{ path, arg, prefix string }{{goBin, "version", "go version go"}, {git, "--version", "git version "}} {
		out, e := run(ctx, "", tool.path, tool.arg)
		if e != nil || !strings.HasPrefix(out, tool.prefix) {
			if ctx.Err() != nil {
				return Tools{}, ctx.Err()
			}
			return Tools{}, fmt.Errorf("%s is not the expected tool (%s)", tool.path, strings.TrimSpace(out))
		}
		if tool.arg == "version" {
			fields := strings.Fields(out)
			if len(fields) < 4 || !version.IsValid(fields[2]) || version.Compare(fields[2], "go1.25.0") < 0 {
				return Tools{}, fmt.Errorf("Go 1.25 or newer is required; got %q", strings.TrimSpace(out))
			}
		}
	}
	return tools, nil
}

func run(ctx context.Context, dir, path string, args ...string) (string, error) {
	return runWithIndex(ctx, dir, path, "", args...)
}

func runWithIndex(ctx context.Context, dir, path, index string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = dir
	cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_TERMINAL_PROMPT=0",
		"GIT_ATTR_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1", "GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOFLAGS=", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=0"}
	for _, key := range []string{"PATH", "HOME", "USERPROFILE", "SYSTEMROOT", "TMPDIR", "TMP", "TEMP", "GOCACHE", "LOCALAPPDATA", "XDG_CACHE_HOME"} {
		if val, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+val)
		}
	}
	if index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index)
	}
	configureCancellation(cmd)
	cmd.WaitDelay = 2 * time.Second
	var out bounded
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return out.String(), ctx.Err()
	}
	if out.truncated {
		return out.String(), fmt.Errorf("%s output exceeded %d bytes", filepath.Base(path), outputLimit)
	}
	if err != nil {
		return out.String(), fmt.Errorf("%s %s: %w\n%s", filepath.Base(path), strings.Join(args, " "), err, strings.TrimSpace(out.String()))
	}
	return out.String(), nil
}

// GreetingTest is the trusted test shared by the synthetic repository and its verification snapshot.
const GreetingTest = "package greeting\n\nimport \"testing\"\n\nfunc TestHello(t *testing.T) {\n if got := Hello(); got != \"Hello, world!\" { t.Fatalf(\"unexpected greeting: %q\", got) }\n}\n"

type GitWorkspace struct {
	Tools Tools
	Root  string
}

func (w GitWorkspace) Create(ctx context.Context) (string, error) {
	dir, e := os.MkdirTemp(w.Root, "heimdall-demo-")
	if e != nil {
		return "", e
	}
	// Keep partial workspaces for inspection; report the path even when setup fails.
	fixtures := []struct{ name, data string }{
		{"go.mod", "module example.local/heimdall-demo\n\ngo 1.22\n"},
		{"greeting.go", "package greeting\n"},
		{"greeting_test.go", GreetingTest},
	}
	for _, f := range fixtures {
		if e = os.WriteFile(filepath.Join(dir, f.name), []byte(f.data), 0600); e != nil {
			return dir, e
		}
	}
	for _, a := range [][]string{{"init", "-q", "--template="}, {"add", "--", "."}, {"-c", "user.name=Heimdall Demo", "-c", "user.email=demo@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "Initialize demo fixture"}} {
		if _, e = run(ctx, dir, w.Tools.Git, a...); e != nil {
			return dir, e
		}
	}
	return dir, nil
}
func (w GitWorkspace) Diff(ctx context.Context, dir string) (string, error) {
	// Stage changes only in the throwaway repository, so the diff includes new files.
	if _, e := run(ctx, dir, w.Tools.Git, "add", "-A", "--", "."); e != nil {
		return "", e
	}
	return run(ctx, dir, w.Tools.Git, "--no-pager", "diff", "--cached", "--no-ext-diff", "--no-textconv", "--no-color", "--full-index", "--binary", "HEAD", "--")
}

type GoVerifier struct {
	Tools    Tools
	Commands [][]string
}

func (v GoVerifier) Verify(ctx context.Context, dir string) error {
	for _, argv := range v.Commands {
		args := append([]string{}, argv[1:]...)
		if args[0] == "test" {
			args = append([]string{"test", "-count=1"}, args[1:]...)
		}
		if _, e := run(ctx, dir, v.Tools.Go, args...); e != nil {
			return e
		}
	}
	return nil
}
