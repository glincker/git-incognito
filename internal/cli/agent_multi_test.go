package cli_test

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/cli"
	"github.com/glincker/git-incognito/internal/testutil"
)

func hookAs(t *testing.T, agent, cwd, raw string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := cli.RunWithStdin(cwd, []string{"agent-hook", "--agent", agent}, strings.NewReader(raw), &out, &errb)
	return code, out.String(), errb.String()
}

func TestAgentHookReadsEachAgentsEventShape(t *testing.T) {
	_, _, proj := linked(t)
	notes := filepath.Join(proj, ".incognito", "plan.md")
	j := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	cases := []struct {
		name, agent, event string
		want               int
	}{
		{"gemini read_file on a note", "gemini", j(map[string]any{"tool_name": "read_file", "cwd": proj, "tool_input": map[string]any{"file_path": notes}}), 2},
		{"gemini list_directory on the notes dir", "gemini", j(map[string]any{"tool_name": "list_directory", "cwd": proj, "tool_input": map[string]any{"dir_path": filepath.Join(proj, ".incognito")}}), 2},
		{"gemini shell naming the notes", "gemini", j(map[string]any{"tool_name": "run_shell_command", "cwd": proj, "tool_input": map[string]any{"command": "cat .incognito/plan.md"}}), 2},
		{"gemini ordinary read", "gemini", j(map[string]any{"tool_name": "read_file", "cwd": proj, "tool_input": map[string]any{"file_path": filepath.Join(proj, "README.md")}}), 0},
		{"codex bash on the notes", "codex", j(map[string]any{"tool_name": "Bash", "cwd": proj, "tool_input": map[string]any{"command": "cat .incognito/plan.md"}}), 2},
		{"codex argv command", "codex", j(map[string]any{"tool_name": "Bash", "cwd": proj, "tool_input": map[string]any{"command": []string{"bash", "-lc", "cat .incognito/plan.md"}}}), 2},
		{"codex apply_patch into the notes", "codex", j(map[string]any{"tool_name": "apply_patch", "cwd": proj, "tool_input": map[string]any{"command": "*** Begin Patch\n*** Update File: .incognito/plan.md\n@@\n+x\n*** End Patch\n"}}), 2},
		{"codex apply_patch elsewhere", "codex", j(map[string]any{"tool_name": "apply_patch", "cwd": proj, "tool_input": map[string]any{"command": "*** Begin Patch\n*** Update File: src/a.go\n@@\n+x\n*** End Patch\n"}}), 0},
		{"cursor beforeReadFile on a note", "cursor", j(map[string]any{"file_path": notes, "content": "private"}), 2},
		{"cursor beforeShellExecution on the notes", "cursor", j(map[string]any{"command": "cat .incognito/plan.md", "cwd": proj}), 2},
		{"cursor attachment of a note", "cursor", j(map[string]any{"file_path": filepath.Join(proj, "a.md"), "cwd": proj, "attachments": []any{map[string]any{"type": "file", "file_path": notes}}}), 2},
		{"cursor ordinary shell", "cursor", j(map[string]any{"command": "go test ./...", "cwd": proj}), 0},
	}
	for _, tc := range cases {
		code, out, errb := hookAs(t, tc.agent, proj, tc.event)
		if code != tc.want {
			t.Errorf("%s: want exit %d, got %d (out %q err %q)", tc.name, tc.want, code, out, errb)
		}
		if tc.want == 2 && !strings.Contains(errb, "blocked") {
			t.Errorf("%s: the reason goes to stderr: %q", tc.name, errb)
		}
	}
}

func TestAgentHookAnswersInEachAgentsDialect(t *testing.T) {
	_, _, proj := linked(t)
	ok := `{"cwd":` + jsonStr(proj) + `,"command":"echo hi"}`
	if _, out, _ := hookAs(t, "cursor", proj, ok); strings.TrimSpace(out) != `{"permission":"allow"}` {
		t.Fatalf("cursor blocks a hook that prints nothing, got %q", out)
	}
	gem := `{"tool_name":"run_shell_command","cwd":` + jsonStr(proj) + `,"tool_input":{"command":"echo hi"}}`
	if _, out, _ := hookAs(t, "gemini", proj, gem); strings.TrimSpace(out) != `{"decision":"allow"}` {
		t.Fatalf("gemini wants a JSON allow, got %q", out)
	}
	if _, out, _ := hookAs(t, "codex", proj, gem); out != "" {
		t.Fatalf("codex and claude stay silent on allow, got %q", out)
	}
}

func jsonStr(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestAgentHookShipWithFindingsAsksOrBlocks(t *testing.T) {
	proj, note := guarded(t)
	write(t, proj, "docs/guide.md", note)
	testutil.Git(t, proj, "add", "docs/guide.md")
	ev := `{"cwd":` + jsonStr(proj) + `,"command":"git commit -m x","tool_name":"Bash","tool_input":{"command":"git commit -m x"}}`
	if code, out, _ := hookAs(t, "cursor", proj, ev); code != 0 || !strings.Contains(out, `"permission":"ask"`) {
		t.Fatalf("cursor can ask: %d %q", code, out)
	}
	if code, _, errb := hookAs(t, "codex", proj, ev); code != 2 || !strings.Contains(errb, "guard found") {
		t.Fatalf("codex has no ask, so it blocks: %d %q", code, errb)
	}
	if code, _, _ := hookAs(t, "gemini", proj, ev); code != 2 {
		t.Fatalf("gemini has no ask, so it blocks: %d", code)
	}
	if code, out, _ := hookAs(t, "claude", proj, ev); code != 0 || !strings.Contains(out, `"permissionDecision":"ask"`) {
		t.Fatalf("claude keeps asking: %d %q", code, out)
	}
}

func TestAgentHookRefusesAnEventTooLargeToInspect(t *testing.T) {
	_, _, proj := linked(t)
	t.Setenv("GITINCOGNITO_AGENT_HOOK_MAX_BYTES", "64")
	big := `{"file_path":"/tmp/x","content":"` + strings.Repeat("a", 500) + `"}`
	if code, _, errb := hookAs(t, "cursor", proj, big); code != 2 || !strings.Contains(errb, "too large") {
		t.Fatalf("an unreadable event must block: %d %q", code, errb)
	}
}

func TestAgentHookPrintConfigIsValidForEveryAgent(t *testing.T) {
	d := t.TempDir()
	for _, a := range []string{"claude", "codex", "cursor", "gemini"} {
		code, out := run(t, d, "agent-hook", "--print-config", a, "--json")
		var v struct {
			OK     bool
			Path   string
			Config string
		}
		if code != 0 || json.Unmarshal([]byte(out), &v) != nil || !v.OK || v.Config == "" || hasDash(v.Config) {
			t.Fatalf("%s: %d %s", a, code, out)
		}
		switch a {
		case "codex":
			if !strings.Contains(v.Config, "[[hooks.PreToolUse.hooks]]") {
				t.Fatalf("codex config: %s", v.Config)
			}
		default:
			var parsed any
			if err := json.Unmarshal([]byte(v.Config), &parsed); err != nil {
				t.Fatalf("%s config is not json: %v\n%s", a, err, v.Config)
			}
		}
		if a != "claude" && !strings.Contains(v.Config, "agent-hook --agent "+a) {
			t.Fatalf("%s config must pass its own agent flag: %s", a, v.Config)
		}
	}
	if code, _ := run(t, d, "agent-hook", "--print-config", "vim"); code == 0 {
		t.Fatal("unknown agent accepted")
	}
}
