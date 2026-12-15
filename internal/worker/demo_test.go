package worker

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ali-Nasir-01/Heimdall/internal/local"
)

func TestHandoff(t *testing.T) {
	tools, err := local.Discover(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	fixture := local.GitWorkspace{Tools: tools, Root: t.TempDir()}
	source, err := fixture.Create(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	manager := local.Worktrees{Git: tools.Git, TempDir: t.TempDir()}
	for _, tc := range []struct{ name, verification string }{
		{"invalid", ""}, {"cancelled", ""}, {"verification cancelled", "interrupted"}, {"provider error", ""}, {"wrong greeting", "failed"}, {"success", "passed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			space, err := manager.Create(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			propose := func(ctx context.Context, b brief) (io.Reader, error) {
				if b.Task != "Implement Hello" || len(b.Files) != 1 || b.Files[target] != initial {
					t.Fatalf("unexpected worker input: %+v", b)
				}
				switch tc.name {
				case "invalid":
					return strings.NewReader(encodePatch(t, "greeting_test.go", initial, sourceFor("Hello"))), nil
				case "provider error":
					return nil, errors.New("private diagnostics")
				case "cancelled":
					response, err := fakeProvider(ctx, b)
					cancel()
					return response, err
				case "wrong greeting":
					return strings.NewReader(encodePatch(t, target, initial, sourceFor("Wrong"))), nil
				default:
					return fakeProvider(ctx, b)
				}
			}
			verify := hostVerifier(tools)
			if tc.name == "verification cancelled" {
				verify = func(ctx context.Context, _, _ string) error {
					cancel()
					return ctx.Err()
				}
			}
			result, err := handoff(ctx, manager, space, "Implement Hello", []string{target}, propose, verify)
			if tc.name == "verification cancelled" && err != context.Canceled {
				t.Fatalf("cancellation error: %v", err)
			}
			if (err == nil) != (tc.verification == "passed") || result.Verification != tc.verification {
				t.Fatalf("result=%+v error=%v", result, err)
			}
			if tc.name == "cancelled" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if err != nil && strings.Contains(err.Error(), "private diagnostics") {
				t.Fatal("provider error leaked")
			}
			diff, err := manager.Diff(t.Context(), space.Path)
			if err != nil || diff != result.CandidateDiff || (diff == "") != (tc.verification == "") {
				t.Fatalf("unexpected candidate diff %q (%v)", diff, err)
			}
			data, err := os.ReadFile(filepath.Join(source, target))
			if err != nil || string(data) != initial {
				t.Fatalf("source changed: %q %v", data, err)
			}
		})
	}
}
