package greeting

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// Check observable runtime settings from the trusted fixture itself.
func TestFixtureRestrictions(t *testing.T) {
	if os.Getuid() != 65534 || os.Getgid() != 65534 {
		t.Fatal("unexpected fixture user")
	}
	if _, err := os.Stat("/var/run/docker.sock"); !os.IsNotExist(err) {
		t.Fatal("unexpected Docker socket")
	}
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(data))
	}
	status := strings.Split(read("/proc/self/status"), "\n")
	for _, line := range []string{"NoNewPrivs:\t1", "Seccomp:\t2", "CapEff:\t0000000000000000"} {
		if !slices.Contains(status, line) {
			t.Fatalf("missing process restriction %s", line)
		}
	}
	for _, line := range strings.Split(read("/proc/net/dev"), "\n") {
		if device, _, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(device) != "lo" {
			t.Fatal("unexpected network device")
		}
	}
	readonly := map[string]bool{}
	for _, line := range strings.Split(read("/proc/self/mountinfo"), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 6 {
			readonly[fields[4]] = slices.Contains(strings.Split(fields[5], ","), "ro")
		}
	}
	if !readonly["/"] || !readonly["/fixture"] {
		t.Fatal("expected read-only root and fixture")
	}
	for file, limit := range map[string]string{
		"cpu.max": "100000 100000", "memory.max": "805306368", "memory.swap.max": "0", "pids.max": "96",
	} {
		if read("/sys/fs/cgroup/"+file) != limit {
			t.Fatalf("unexpected %s", file)
		}
	}
}
