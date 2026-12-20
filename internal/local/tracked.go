package local

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// TrackedFile reads one small, unchanged top-level file from a private fixture.
// Match the exact Git path even on case-insensitive filesystems.
func (w Worktrees) TrackedFile(ctx context.Context, dir, name string, limit int) (string, error) {
	invalid := errors.New("expected an unchanged tracked regular fixture file within the byte limit")
	if !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "\\:\x00") {
		return "", invalid
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 != 0 || info.Size() > int64(limit) {
		return "", invalid
	}
	entry, err := w.command(ctx, dir, "", "--literal-pathspecs", "ls-tree", "-z", "HEAD", "--", name)
	if err != nil {
		return "", err
	}
	metadata, found, _ := strings.Cut(entry, "\t")
	hash, regular := strings.CutPrefix(metadata, "100644 blob ")
	if !regular || !oid(hash) || found != name+"\x00" {
		return "", invalid
	}
	content, err := w.command(ctx, dir, "", "cat-file", "blob", hash)
	if err != nil {
		return "", err
	}
	if len(content) > limit || int64(len(content)) != info.Size() {
		return "", invalid
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil || !os.SameFile(info, current) {
		return "", invalid
	}
	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil || string(data) != content {
		return "", invalid
	}
	return content, nil
}
