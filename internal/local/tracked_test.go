package local

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTrackedFile(t *testing.T) {
	manager, repo := sampleRepository(t)
	ctx := t.Context()
	const name = "tracked.txt"
	const original = "original\n"
	text, err := manager.TrackedFile(ctx, repo, name, len(original))
	if err != nil || text != original {
		t.Fatalf("got %q (%v)", text, err)
	}
	reject := func(name string, limit int) {
		t.Helper()
		if content, err := manager.TrackedFile(ctx, repo, name, limit); err == nil || content != "" {
			t.Fatalf("accepted %q with limit %d", name, limit)
		}
	}
	reject(name, len(original)-1)
	reject("../tracked.txt", 1024)
	reject("./tracked.txt", 1024)
	reject("TRACKED.txt", 1024)
	writeFile(t, filepath.Join(repo, "extra.txt"), original)
	reject("extra.txt", 1024)
	path := filepath.Join(repo, name)
	writeFile(t, path, "modified\n")
	reject(name, 1024)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("extra.txt", path); err != nil {
		t.Fatal(err)
	}
	reject(name, 1024)
	manager.testGit(t, repo, "add", "--", name)
	manager.testGit(t, repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "track symlink")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, original)
	reject(name, 1024)
}
