package worker

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/Ali-Nasir-01/Heimdall/internal/local"
)

//go:embed testdata/controls_test.go
var controlTest string

var goTestArgs = []string{"test", "-count=1", "-p=1", "-timeout=20s", target, "greeting_test.go", "controls_test.go"}

// Official golang:1.26-alpine manifest. Engine create only uses a local image.
const fixtureImage = "golang@sha256:3082400e369fa24d5fc60bca20edab3f6d604e0c5a690ec66b295eff4dd87ade"

const (
	fixtureUser = "65534:65534"
	scratch     = "rw,exec,nosuid,nodev,size=384m,mode=1777"
	memoryBytes = 768 << 20
)

func verifyDocker(ctx context.Context, _ string, content string) error {
	socket := "/var/run/docker.sock"
	switch runtime.GOOS {
	case "linux":
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return errors.New("cannot determine local OrbStack socket")
		}
		socket = filepath.Join(home, ".orbstack/run/docker.sock")
	default:
		return errors.New("restricted verification requires Linux Docker Engine or macOS OrbStack")
	}
	return dockerEngine(socket).verify(ctx, content)
}

// Stage only the validated candidate and Heimdall's own tests. No directory
// walk, links, checkout, repository metadata or host toolchain enter the job.
func snapshot(parent, content string) (string, error) {
	if !greetingSource.MatchString(content) {
		return "", errors.New("restricted verification requires the trusted greeting template")
	}
	dir := filepath.Join(parent, "fixture")
	if err := os.Mkdir(dir, 0755); err != nil {
		return "", err
	}
	for name, data := range map[string]string{target: content, "greeting_test.go": local.GreetingTest, "controls_test.go": controlTest} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(data), 0444); err != nil {
			return "", err
		}
		if err := os.Chmod(path, 0444); err != nil {
			return "", err
		}
	}
	// The outer parent stays private. UID 65534 must be able to read the mount.
	if err := os.Chmod(dir, 0555); err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(dir)
}

func fixtureJob(dir string) map[string]any {
	return map[string]any{
		"Image": fixtureImage, "User": fixtureUser, "WorkingDir": "/fixture",
		"Entrypoint": []string{"/usr/local/go/bin/go"},
		"Cmd":        goTestArgs,
		"Env": []string{
			"HOME=/tmp", "GOCACHE=/tmp/cache", "GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local",
			"GO111MODULE=off", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=0", "GOMAXPROCS=1",
		},
		"Healthcheck": map[string]any{"Test": []string{"NONE"}},
		"HostConfig": map[string]any{
			"NetworkMode": "none", "IpcMode": "none", "ReadonlyRootfs": true,
			"CapDrop": []string{"ALL"}, "SecurityOpt": []string{"no-new-privileges"},
			"Memory": memoryBytes, "MemorySwap": memoryBytes, "NanoCpus": 1_000_000_000, "PidsLimit": 96,
			"LogConfig": map[string]string{"Type": "none"},
			"Tmpfs":     map[string]string{"/tmp": scratch},
			"Mounts": []map[string]any{{
				"Type": "bind", "Source": dir, "Target": "/fixture", "ReadOnly": true,
				"BindOptions": map[string]bool{"NonRecursive": true},
			}},
		},
	}
}

func (engine engineClient) verify(parent context.Context, content string) (err error) {
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	var info struct {
		OSType, CgroupVersion                                        string
		MemoryLimit, SwapLimit, CpuCfsQuota, CpuCfsPeriod, PidsLimit bool
		SecurityOptions                                              []string
	}
	if err = engine.request(ctx, "GET", "/info", nil, 200, &info); err != nil {
		return err
	}
	if info.OSType != "linux" || info.CgroupVersion != "2" || !info.MemoryLimit || !info.SwapLimit || !info.CpuCfsQuota ||
		!info.CpuCfsPeriod || !info.PidsLimit || !slices.Contains(info.SecurityOptions, "name=seccomp,profile=builtin") {
		return errors.New("Docker requires Linux cgroup v2 with CPU, memory, swap and PID limits and built-in seccomp")
	}

	root, err := os.MkdirTemp("", "heimdall-verify-")
	if err != nil {
		return err
	}
	defer func() {
		_ = os.Chmod(filepath.Join(root, "fixture"), 0700)
		err = errors.Join(err, os.RemoveAll(root))
	}()
	dir, err := snapshot(root, content)
	if err != nil {
		return err
	}

	return engine.run(ctx, dir)
}

func (engine engineClient) run(ctx context.Context, dir string) (err error) {
	// Keep a unique handle even if cancellation interrupts the create response.
	name := "heimdall-" + rand.Text()
	var created struct {
		ID       string
		Warnings []string
	}
	err = engine.request(ctx, "POST", "/containers/create?name="+name, fixtureJob(dir), 201, &created)
	if errors.Is(err, errMissingImage) || errors.Is(err, errConflict) {
		return err
	}
	// Use the immutable container ID once creation is confirmed.
	handle := name
	if len(created.ID) == 64 {
		if _, decodeErr := hex.DecodeString(created.ID); decodeErr == nil {
			handle = created.ID
		}
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if removeErr := engine.request(cleanup, "DELETE", "/containers/"+handle+"?force=true&v=true", nil, 204, nil); removeErr != nil {
			err = errors.Join(err, fmt.Errorf("could not confirm removal of %s: %w", name, removeErr))
		}
	}()
	if err != nil {
		return err
	}
	if handle == name || len(created.Warnings) > 0 {
		return errors.New("Docker did not accept the requested restrictions cleanly")
	}
	path := "/containers/" + handle
	if err = engine.check(ctx, path, dir); err != nil {
		return err
	}
	if err = engine.request(ctx, "POST", path+"/start", nil, 204, nil); err != nil {
		return err
	}
	var wait struct {
		StatusCode *int
		Error      any
	}
	if err = engine.request(ctx, "POST", path+"/wait", nil, 200, &wait); err != nil {
		return err
	}
	if wait.StatusCode == nil || wait.Error != nil {
		return errors.New("Docker returned no reliable exit status")
	}
	if *wait.StatusCode != 0 {
		return fmt.Errorf("restricted fixture test exited with status %d", *wait.StatusCode)
	}
	return nil
}
