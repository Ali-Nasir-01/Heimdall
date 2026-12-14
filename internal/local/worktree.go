package local

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Worktree describes a detached Git worktree created by Heimdall.
type Worktree struct {
	Path      string `json:"path"`
	Base      string `json:"base"`
	Source    string `json:"source"`
	CommonDir string `json:"-"`
}

type Worktrees struct {
	Git     string
	TempDir string
}

func DiscoverWorktrees() (Worktrees, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return Worktrees{}, fmt.Errorf("Git is required: %w", err)
	}
	return Worktrees{Git: git}, nil
}

const manifestName = "heimdall-workspace.json"

func (w Worktrees) command(ctx context.Context, dir, index string, args ...string) (string, error) {
	prefix := []string{"--no-pager", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false", "-c", "core.attributesFile=" + os.DevNull, "-c", "submodule.recurse=false"}
	return runWithIndex(ctx, dir, w.Git, index, append(prefix, args...)...)
}

func (w Worktrees) rejectFilters(ctx context.Context, dir string) error {
	names, err := w.command(ctx, dir, "", "config", "--null", "--name-only", "--list")
	if err != nil {
		return err
	}
	// Checkout and diff must not invoke external clean, smudge or process filters.
	for _, name := range strings.Split(names, "\x00") {
		if strings.HasPrefix(strings.ToLower(name), "filter.") {
			return fmt.Errorf("repositories with configured Git filters are not supported")
		}
	}
	return nil
}

func oid(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	b, err := hex.DecodeString(s)
	return err == nil && len(b) > 0
}

func (w Worktrees) info(ctx context.Context, dir, flag string) (string, error) {
	value, err := w.command(ctx, dir, "", "rev-parse", "--path-format=absolute", flag)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(strings.TrimSuffix(value, "\n"))
}

type manifest struct {
	Base      string `json:"base"`
	CommonDir string `json:"common_dir"`
}

func (w Worktrees) Create(ctx context.Context, repo string) (Worktree, error) {
	root, err := w.info(ctx, repo, "--show-toplevel")
	if err != nil {
		return Worktree{}, fmt.Errorf("open source Git checkout: %w", err)
	}
	base, err := w.command(ctx, root, "", "rev-parse", "--verify", "HEAD^{commit}")
	base = strings.TrimSpace(base)
	if err != nil || !oid(base) {
		if ctx.Err() != nil {
			return Worktree{}, ctx.Err()
		}
		return Worktree{}, fmt.Errorf("workspace create requires a source repository with a committed HEAD")
	}
	if err = w.rejectFilters(ctx, root); err != nil {
		return Worktree{}, err
	}
	common, err := w.info(ctx, root, "--git-common-dir")
	if err != nil {
		return Worktree{}, err
	}

	parent, err := os.MkdirTemp(w.TempDir, "heimdall-worktree-")
	if err != nil {
		return Worktree{}, err
	}
	parent, err = filepath.EvalSymlinks(parent)
	if err != nil {
		return Worktree{}, err
	}
	path := filepath.Join(parent, "checkout")
	// Register the detached worktree before materializing it so its own effective
	// configuration (including conditional includes) can be checked.
	if _, err = w.command(ctx, root, "", "worktree", "add", "--detach", "--no-checkout", "--", path, base); err != nil {
		_ = os.Remove(parent) // only removes an empty, freshly allocated directory
		return Worktree{}, err
	}
	p := Worktree{Path: path, Base: base, Source: root, CommonDir: common}
	if err = w.rejectFilters(ctx, path); err != nil {
		return p, fmt.Errorf("worktree kept at %s: %w", path, err)
	}
	// This is a new, empty checkout, never the user's original worktree.
	if _, err = w.command(ctx, path, "", "reset", "--hard", base); err != nil {
		return p, fmt.Errorf("worktree kept at %s: %w", path, err)
	}
	body, err := json.Marshal(manifest{Base: base, CommonDir: common})
	if err != nil {
		return p, err
	}
	if err = os.WriteFile(filepath.Join(parent, manifestName), body, 0600); err != nil {
		return p, fmt.Errorf("worktree kept at %s: write metadata: %w", path, err)
	}
	return p, nil
}

func (w Worktrees) Diff(ctx context.Context, path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if filepath.Base(path) != "checkout" || !strings.HasPrefix(filepath.Base(filepath.Dir(path)), "heimdall-worktree-") {
		return "", fmt.Errorf("expected a checkout created by heimdall workspace create")
	}
	info, err := os.Lstat(filepath.Join(filepath.Dir(path), manifestName))
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return "", fmt.Errorf("Heimdall workspace metadata is missing or invalid")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), manifestName))
	if err != nil {
		return "", err
	}
	var m manifest
	if json.Unmarshal(data, &m) != nil || !oid(m.Base) || m.CommonDir == "" {
		return "", fmt.Errorf("invalid Heimdall workspace metadata")
	}
	root, err := w.info(ctx, path, "--show-toplevel")
	if err != nil {
		return "", err
	}
	common, err := w.info(ctx, path, "--git-common-dir")
	if err != nil {
		return "", err
	}
	if root != path || common != m.CommonDir {
		return "", fmt.Errorf("checkout does not match the recorded Heimdall worktree")
	}
	if err = w.rejectFilters(ctx, path); err != nil {
		return "", err
	}

	dir, err := os.MkdirTemp(w.TempDir, "heimdall-index-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir) // private scratch, never the checkout
	index := filepath.Join(dir, "index")
	if _, err = w.command(ctx, path, index, "read-tree", "HEAD"); err != nil {
		return "", err
	}
	if _, err = w.command(ctx, path, index, "add", "--intent-to-add", "--", "."); err != nil {
		return "", err
	}
	return w.command(ctx, path, index, "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--full-index", "--binary", "--ignore-submodules=dirty", m.Base, "--")
}
