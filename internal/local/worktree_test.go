package local

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (w Worktrees) testGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := w.command(context.Background(), dir, "", args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func writeFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func sampleRepository(t *testing.T) (Worktrees, string) {
	t.Helper()
	manager, err := DiscoverWorktrees()
	if err != nil {
		t.Fatal(err)
	}
	manager.TempDir = t.TempDir()
	repo := t.TempDir()
	manager.testGit(t, repo, "init", "-q", "--template=")
	writeFile(t, filepath.Join(repo, "tracked.txt"), "original\n")
	writeFile(t, filepath.Join(repo, "delete.txt"), "not needed\n")
	writeFile(t, filepath.Join(repo, ".gitignore"), "secret.txt\n")
	manager.testGit(t, repo, "add", "--", ".")
	manager.testGit(t, repo, "-c", "user.name=Test", "-c", "user.email=tests@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "initialize fixture")
	return manager, repo
}
func TestWorktreesIsolateSourceAndDiff(t *testing.T) {
	manager, repo := sampleRepository(t)
	writeFile(t, filepath.Join(repo, "tracked.txt"), "staged primary change\n")
	manager.testGit(t, repo, "add", "tracked.txt")
	writeFile(t, filepath.Join(repo, "tracked.txt"), "unstaged primary change\n")
	writeFile(t, filepath.Join(repo, "untracked.txt"), "primary only\n")
	status := manager.testGit(t, repo, "status", "--porcelain=v1")
	base := strings.TrimSpace(manager.testGit(t, repo, "rev-parse", "HEAD"))
	ctx := context.Background()
	space, err := manager.Create(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if space.Base != base {
		t.Fatalf("base = %q", space.Base)
	}
	if heads := manager.testGit(t, space.Path, "branch", "--show-current"); heads != "" {
		t.Fatalf("branch = %q, want detached", heads)
	}
	if b, e := os.ReadFile(filepath.Join(space.Path, "tracked.txt")); e != nil || string(b) != "original\n" {
		t.Fatalf("fixture content = %q %v", b, e)
	}
	if _, e := os.Stat(filepath.Join(space.Path, "untracked.txt")); !os.IsNotExist(e) {
		t.Fatalf("source-only path visible: %v", e)
	}

	writeFile(t, filepath.Join(space.Path, "tracked.txt"), "workspace edit\n")
	manager.testGit(t, space.Path, "add", "tracked.txt") // don't reset or rewrite the real index
	writeFile(t, filepath.Join(space.Path, "new.txt"), "new content\n")
	writeFile(t, filepath.Join(space.Path, "secret.txt"), "ignored secret\n")
	if err = os.Remove(filepath.Join(space.Path, "delete.txt")); err != nil {
		t.Fatal(err)
	}
	index := strings.TrimSpace(manager.testGit(t, space.Path, "rev-parse", "--git-path", "index"))
	before, e := os.ReadFile(index)
	if e != nil {
		t.Fatal(e)
	}
	diff, e := manager.Diff(ctx, space.Path)
	if e != nil {
		t.Fatal(e)
	}
	for _, needle := range []string{"+workspace edit", "new file mode", "deleted file mode", "+new content"} {
		if !strings.Contains(diff, needle) {
			t.Fatalf("missing %q in:\n%s", needle, diff)
		}
	}
	if strings.Contains(diff, "ignored secret") || strings.Contains(diff, "primary change") {
		t.Fatalf("unexpected content in:\n%s", diff)
	}
	after, e := os.ReadFile(index)
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("real worktree index was modified")
	}
	if got := manager.testGit(t, repo, "status", "--porcelain=v1"); got != status {
		t.Fatalf("source status changed: %q -> %q", status, got)
	}
	if got := strings.TrimSpace(manager.testGit(t, repo, "rev-parse", "HEAD")); got != base {
		t.Fatalf("source HEAD changed: %q -> %q", base, got)
	}
}
func TestWorktreesKeepOriginalBaseAfterWorkspaceCommit(t *testing.T) {
	manager, repo := sampleRepository(t)
	ctx := context.Background()
	space, e := manager.Create(ctx, repo)
	if e != nil {
		t.Fatal(e)
	}
	writeFile(t, filepath.Join(space.Path, "tracked.txt"), "commit in workspace\n")
	manager.testGit(t, space.Path, "add", "tracked.txt")
	manager.testGit(t, space.Path, "-c", "user.name=Test", "-c", "user.email=tests@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "workspace change")
	got, e := manager.Diff(ctx, space.Path)
	if e != nil || !strings.Contains(got, "+commit in workspace") {
		t.Fatalf("diff = %q, %v", got, e)
	}
}
func TestWorktreesRejectUnmanagedPathsAndExternalFilters(t *testing.T) {
	manager, repo := sampleRepository(t)
	ctx := context.Background()
	if _, e := manager.Diff(ctx, repo); e == nil {
		t.Fatal("accepted unmanaged checkout")
	}
	manager.testGit(t, repo, "config", "filter.sample.smudge", "cat")
	if _, e := manager.Create(ctx, repo); e == nil || !strings.Contains(e.Error(), "Git filters") {
		t.Fatalf("error = %v", e)
	}
}
func TestWorktreesRequireCommittedHEAD(t *testing.T) {
	manager, err := DiscoverWorktrees()
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	manager.testGit(t, repo, "init", "-q", "--template=")
	if _, err := manager.Create(context.Background(), repo); err == nil || !strings.Contains(err.Error(), "committed HEAD") {
		t.Fatalf("error = %v", err)
	}
}
