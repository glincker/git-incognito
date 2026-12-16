package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/cli"
)

func hook(t *testing.T, cwd string, ev map[string]any) (int, string) {
	t.Helper()
	b, _ := json.Marshal(ev)
	var out, errb bytes.Buffer
	code := cli.RunWithStdin(cwd, []string{"agent-hook"}, bytes.NewReader(b), &out, &errb)
	return code, out.String() + errb.String()
}

func TestAgentSnippet(t *testing.T) {
	code, out := run(t, t.TempDir(), "agent-snippet")
	if code != 0 || !strings.Contains(out, ".incognito/") || hasDash(out) {
		t.Fatalf("%d %s", code, out)
	}
	code, out = run(t, t.TempDir(), "agent-snippet", "--json")
	var v struct {
		OK      bool
		Snippet string
	}
	if code != 0 || json.Unmarshal([]byte(out), &v) != nil || !v.OK || v.Snippet == "" {
		t.Fatalf("%d %s", code, out)
	}
}

func TestAgentHookBlocksPrivatePaths(t *testing.T) {
	_, _, proj := linked(t)
	notes := filepath.Join(proj, ".incognito")
	if err := os.WriteFile(filepath.Join(notes, "plan.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []map[string]any{
		{"tool_name": "Read", "cwd": proj, "tool_input": map[string]any{"file_path": filepath.Join(notes, "plan.md")}},
		{"tool_name": "Write", "cwd": proj, "tool_input": map[string]any{"file_path": ".incognito/new.md"}},
		{"tool_name": "Bash", "cwd": proj, "tool_input": map[string]any{"command": "cat .incognito/plan.md"}},
	} {
		if code, out := hook(t, proj, ev); code != 2 {
			t.Fatalf("want block for %v, got %d %s", ev["tool_name"], code, out)
		}
	}
	allowed := []map[string]any{
		{"tool_name": "Read", "cwd": proj, "tool_input": map[string]any{"file_path": filepath.Join(proj, "README.md")}},
		{"tool_name": "Bash", "cwd": proj, "tool_input": map[string]any{"command": "git-incognito status"}},
	}
	for _, ev := range allowed {
		if code, out := hook(t, proj, ev); code != 0 {
			t.Fatalf("want allow, got %d %s", code, out)
		}
	}
}

func TestAgentHookBlocksSymlinkIntoNotes(t *testing.T) {
	_, _, proj := linked(t)
	notes := filepath.Join(proj, ".incognito")
	if err := os.WriteFile(filepath.Join(notes, "s.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(proj, "visible.md")
	if err := os.Symlink(filepath.Join(notes, "s.md"), link); err != nil {
		t.Skip("no symlinks")
	}
	ev := map[string]any{"tool_name": "Read", "cwd": proj, "tool_input": map[string]any{"file_path": link}}
	if code, out := hook(t, proj, ev); code != 2 {
		t.Fatalf("%d %s", code, out)
	}
}

func TestAgentHookBadInputAllows(t *testing.T) {
	var out, errb bytes.Buffer
	code := cli.RunWithStdin(t.TempDir(), []string{"agent-hook"}, strings.NewReader("not json"), &out, &errb)
	if code != 0 {
		t.Fatal(code, errb.String())
	}
}

func TestAgentHookWarnsBeforeLeakyCommit(t *testing.T) {
	_, _, proj := linked(t)
	if err := os.WriteFile(filepath.Join(proj, "CLAUDE.local.md"), []byte("private\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	add := exec.Command("git", "add", "-f", "CLAUDE.local.md")
	add.Dir = proj
	if out, err := add.CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	ev := map[string]any{"tool_name": "Bash", "cwd": proj, "tool_input": map[string]any{"command": "git commit -m x"}}
	code, out := hook(t, proj, ev)
	if code != 0 || !strings.Contains(out, `"permissionDecision":"ask"`) {
		t.Fatalf("%d %s", code, out)
	}
}
