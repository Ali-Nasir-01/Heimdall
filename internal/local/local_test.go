package local

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBoundOutput(t *testing.T) {
	var b bounded
	p := make([]byte, outputLimit+32)
	n, err := b.Write(p)
	if n != len(p) || err != nil || b.Len() != outputLimit || !b.truncated {
		t.Fatalf("n=%d err=%v len=%d truncated=%t", n, err, b.Len(), b.truncated)
	}
}
func TestChildDoesNotInheritSecrets(t *testing.T) {
	t.Setenv("HEIMDALL_TEST_SECRET", "should-not-inherit")
	t.Setenv("GIT_CONFIG_COUNT", "99")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := run(ctx, t.TempDir(), os.Args[0], "-test.run=^TestHelperNoSecrets$")
	if err != nil || !strings.Contains(out, "PASS") {
		t.Fatalf("got %q, %v", out, err)
	}
}
func TestHelperNoSecrets(t *testing.T) {
	if _, ok := os.LookupEnv("HEIMDALL_TEST_SECRET"); ok {
		t.Fatal("secret reached child")
	}
	// A normal go test process may have this setting; only the fresh child guarantees filtering.
	if os.Getenv("GOENV") == "off" && os.Getenv("GIT_CONFIG_COUNT") != "" {
		t.Fatal("Git environment injection reached child")
	}
}
func TestAlreadyCancelledCommand(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := run(ctx, t.TempDir(), os.Args[0]); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}
