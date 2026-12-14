package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanCloudPreflight(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DEEPSEEK_API_KEY", "")
	for _, tc := range []struct {
		flags []string
		want  string
	}{
		{[]string{"--backend", "deepseek"}, "--allow-cloud"},
		{[]string{"--backend", "deepseek", "--allow-cloud=false"}, "--allow-cloud"},
		{[]string{"--backend", "codex"}, "unavailable"},
		{[]string{"--backend", "codex", "--allow-cloud"}, "unavailable"},
		{[]string{"--backend", "deepseek", "--allow-cloud"}, "DEEPSEEK_API_KEY"},
		{[]string{"--backend", "deepseek", "--allow-cloud", "--port", "11434"}, "only to Ollama"},
		{[]string{"--backend", "deepseek", "--allow-cloud", "--local-model", "fixture"}, "only to Ollama"},
		{[]string{"--backend", "unknown", "--allow-cloud"}, "unknown planning backend"},
		{[]string{"--local-model", "fixture", "--allow-cloud"}, "requires a cloud backend"},
	} {
		var out, stderr bytes.Buffer
		cmd := root(&out, &stderr)
		in := strings.NewReader("private context")
		cmd.SetIn(in)
		cmd.SetArgs(append([]string{"plan", "task", "--context-stdin"}, tc.flags...))
		err := cmd.ExecuteContext(t.Context())
		if err == nil || !strings.Contains(err.Error(), tc.want) || int64(in.Len()) != in.Size() || out.Len() != 0 {
			t.Fatalf("flags=%v, error=%v, unread=%d, stdout=%s", tc.flags, err, in.Len(), &out)
		}
	}
}

func TestCodexFailsClosed(t *testing.T) {
	bin := t.TempDir()
	t.Chdir(t.TempDir())
	fake := "#!/bin/sh\n: > \"$0.started\"\necho 'private diagnostic' >&2\nexit 1\n"
	executable := filepath.Join(bin, "codex")
	if err := os.WriteFile(executable, []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("OPENAI_API_KEY", "fixture-openai")
	t.Setenv("DEEPSEEK_API_KEY", "fixture-deepseek")
	var out, stderr bytes.Buffer
	got := Main(t.Context(), []string{"plan", "private task", "--backend", "codex", "--allow-cloud", "--json"}, &out, &stderr)
	if got != 2 || out.Len() != 0 || !strings.Contains(stderr.String(), "unavailable") ||
		strings.Contains(stderr.String(), "private") || strings.Contains(stderr.String(), "fixture-") {
		t.Fatalf("exit=%d out=%s stderr=%s", got, &out, &stderr)
	}
	if _, err := os.Stat(executable + ".started"); !os.IsNotExist(err) {
		t.Fatalf("Codex was invoked or marker could not be checked: %v", err)
	}
}

func TestDeepSeekCLIRejectsKeyInContext(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "fake-credential")
	var out, stderr bytes.Buffer
	cmd := root(&out, &stderr)
	cmd.SetArgs([]string{"plan", "Add a greeting", "--backend", "deepseek", "--allow-cloud", "--context-stdin", "--json"})
	cmd.SetIn(strings.NewReader("Contains fake-credential"))
	err := cmd.ExecuteContext(t.Context())
	if err == nil || !strings.Contains(err.Error(), "remove the DeepSeek API key") ||
		strings.Contains(err.Error(), "fake-credential") || out.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("got err=%v out=%s stderr=%s", err, &out, &stderr)
	}
}
