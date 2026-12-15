package worker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ali-Nasir-01/Heimdall/internal/local"
)

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	return f(r)
}

func reply(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestDockerVerification(t *testing.T) {
	for _, tc := range []struct {
		scenario       string
		start, cleanup bool
	}{
		{"success", true, true},
		{"limits unavailable", false, false},
		{"image absent", false, false},
		{"name conflict", false, false},
		{"warning", false, true},
		{"writable mount", false, true},
		{"network mismatch", false, true},
		{"unexpected mount", false, true},
		{"cancel create", false, true},
		{"cancel wait", true, true},
		{"failed test", true, true},
		{"oversized", true, true},
		{"missing status", true, true},
		{"cleanup failure", true, true},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			t.Setenv("HEIMDALL_TEST_MARKER", "fixture-only-marker")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var dir, path string
			var config map[string]any
			var host map[string]any
			started, cleaned := false, false
			transport := fakeTransport(func(r *http.Request) (*http.Response, error) {
				if _, ok := r.Context().Deadline(); !ok {
					t.Fatal("unbounded request")
				}
				if r.Header.Get("Authorization") != "" || r.Header.Get("X-Registry-Auth") != "" {
					t.Fatal("unexpected auth")
				}
				route := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/v1.45")
				switch route {
				case "GET /info":
					if tc.scenario == "limits unavailable" {
						return reply(200, `{"OSType":"linux"}`)
					}
					return reply(200, `{"OSType":"linux","CgroupVersion":"2","MemoryLimit":true,"SwapLimit":true,"CpuCfsQuota":true,"CpuCfsPeriod":true,"PidsLimit":true,"SecurityOptions":["name=seccomp,profile=builtin"]}`)
				case "POST /containers/create":
					name := r.URL.Query().Get("name")
					if !strings.HasPrefix(name, "heimdall-") {
						t.Fatal("missing job name")
					}
					path = "/containers/" + name
					data, err := io.ReadAll(r.Body)
					if err != nil || strings.Contains(string(data), "fixture-only-marker") || json.Unmarshal(data, &config) != nil {
						t.Fatal("invalid create request or host environment leak")
					}
					host = config["HostConfig"].(map[string]any)
					mounts := host["Mounts"].([]any)
					if len(mounts) != 1 {
						t.Fatal("expected one mount")
					}
					mount := mounts[0].(map[string]any)
					dir = mount["Source"].(string)
					if mount["ReadOnly"] != true || mount["Target"] != "/fixture" || mount["Type"] != "bind" ||
						config["Image"] != fixtureImage || config["User"] != "65534:65534" || host["NetworkMode"] != "none" ||
						host["ReadonlyRootfs"] != true || host["Binds"] != nil || host["Devices"] != nil {
						t.Fatal("invalid job settings")
					}
					checkSnapshot(t, dir)
					switch tc.scenario {
					case "image absent":
						return reply(404, "private diagnostics")
					case "name conflict":
						return reply(409, "private diagnostics")
					case "cancel create":
						cancel()
						return nil, ctx.Err()
					}
					id := strings.Repeat("a", 64)
					path = "/containers/" + id
					if tc.scenario == "warning" {
						return reply(201, `{"Id":"`+id+`","Warnings":["unsupported limit"]}`)
					}
					return reply(201, `{"Id":"`+id+`"}`)
				case "GET " + path + "/json":
					mounts := []map[string]any{{"Type": "bind", "Source": dir, "Destination": "/fixture", "RW": tc.scenario == "writable mount"}}
					if tc.scenario == "unexpected mount" {
						mounts = append(mounts, map[string]any{"Type": "volume"})
					}
					if tc.scenario == "network mismatch" {
						host["NetworkMode"] = "default"
					}
					data, err := json.Marshal(map[string]any{"Config": config, "HostConfig": host, "Mounts": mounts})
					if err != nil {
						t.Fatal(err)
					}
					return reply(200, string(data))
				case "POST " + path + "/start":
					started = true
					return reply(204, "")
				case "POST " + path + "/wait":
					switch tc.scenario {
					case "cancel wait":
						cancel()
						return nil, ctx.Err()
					case "failed test":
						return reply(200, `{"StatusCode":1}`)
					case "oversized":
						return reply(200, `{"StatusCode":0}`+strings.Repeat(" ", 128<<10))
					case "missing status":
						return reply(200, "{}")
					}
					return reply(200, `{"StatusCode":0}`)
				case "DELETE " + path:
					if r.Context().Err() != nil || r.URL.Query().Get("force") != "true" {
						t.Fatal("cleanup must survive cancellation")
					}
					cleaned = true
					if tc.scenario == "cleanup failure" {
						return reply(500, "private diagnostics")
					}
					return reply(204, "")
				default:
					t.Fatalf("unexpected engine request %s", route)
					return nil, nil
				}
			})
			err := (engineClient{transport}).verify(ctx, sourceFor("Hello, world!"))
			if (err == nil) != (tc.scenario == "success") || started != tc.start || cleaned != tc.cleanup {
				t.Fatalf("start=%t cleanup=%t err=%v", started, cleaned, err)
			}
			if err != nil && strings.Contains(err.Error(), "private diagnostics") {
				t.Fatal("engine error leaked")
			}
			if ctx.Err() != nil && !errors.Is(err, ctx.Err()) {
				t.Fatal("lost cancellation")
			}
			if dir != "" {
				if _, err := os.Stat(dir); !os.IsNotExist(err) {
					t.Fatal("left a staged fixture")
				}
			}
		})
	}
}

func checkSnapshot(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			t.Fatal("snapshot must contain regular files only")
		}
		names = append(names, entry.Name())
	}
	if !slices.Equal(names, []string{"controls_test.go", "greeting.go", "greeting_test.go"}) {
		t.Fatalf("files: %q", names)
	}
	for name, want := range map[string]string{target: sourceFor("Hello, world!"), "greeting_test.go": local.GreetingTest, "controls_test.go": controlTest} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(data) != want {
			t.Fatalf("unexpected %s", name)
		}
	}
}

func TestUnavailableEngine(t *testing.T) {
	engine := dockerEngine(filepath.Join(t.TempDir(), "absent.sock"))
	err := engine.verify(t.Context(), sourceFor("Hello, world!"))
	if err == nil || !strings.Contains(err.Error(), "local Docker engine") {
		t.Fatalf("missing engine: %v", err)
	}
}
