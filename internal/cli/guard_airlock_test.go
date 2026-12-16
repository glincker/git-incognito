package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/cli"
)

func runIn(t *testing.T, cwd, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := cli.RunWithStdin(cwd, args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func leakText() string { return strings.Join(strings.Split(prose("alpha", 80), "\n")[:25], "\n") }

func TestCheckStdin(t *testing.T) {
	proj, _ := guarded(t)
	cases := []struct {
		name, in string
		args     []string
		env      map[string]string
		want     int
	}{
		{"leak", leakText(), nil, nil, 2},
		{"leak with kind", leakText(), []string{"--kind", "pr-body"}, nil, 2},
		{"clean", "A short, public sentence about the release notes that is long enough to scan.", nil, nil, 0},
		{"bad kind", "x", []string{"--kind", "poem"}, nil, 1},
		{"oversize", strings.Repeat("a", 3000), nil, map[string]string{"GITINCOGNITO_GUARD_STDIN_MAX_KB": "1"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			code, out, errs := runIn(t, proj, tc.in, append([]string{"guard", "check", "--stdin", "--json"}, tc.args...)...)
			if code != tc.want {
				t.Fatalf("exit %d, want %d: %s %s", code, tc.want, out, errs)
			}
			if strings.Contains(out+errs, "rotate the credentials") {
				t.Fatal("private text must never appear in the output")
			}
			if tc.want == 2 {
				var rep struct {
					Schema   int
					OK       bool
					Mode     string
					Findings []struct{ Kind, Path string }
				}
				if err := json.Unmarshal([]byte(out), &rep); err != nil || rep.OK || rep.Mode != "stdin" || rep.Findings[0].Path != "plan.md" {
					t.Fatalf("bad report %+v: %v", rep, err)
				}
			}
		})
	}
}

func payload(t *testing.T, cwd, tool string, input map[string]any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"cwd": cwd, "hook_event_name": "PreToolUse", "tool_name": tool, "tool_input": input})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAirlockShapes(t *testing.T) {
	proj, _ := guarded(t)
	write(t, proj, "body.md", leakText())
	write(t, proj, "pub.md", "A public changelog entry: faster startup, fewer allocations, and a clearer error when the remote is missing.")
	leak := leakText()
	pub := "Public summary: faster startup, fewer allocations, a clearer error when the remote is missing."
	cases := []struct {
		name, tool string
		input      map[string]any
		want       int
	}{
		{"git commit -m", "Bash", map[string]any{"command": "git commit -m \"" + leak + "\""}, 2},
		{"git commit heredoc", "Bash", map[string]any{"command": "git commit -F - <<'EOF'\n" + leak + "\nEOF"}, 2},
		{"gh pr create body", "Bash", map[string]any{"command": "gh pr create --title t --body '" + leak + "'"}, 2},
		{"gh pr create body-file", "Bash", map[string]any{"command": "gh pr create --title t --body-file body.md"}, 2},
		{"gh issue comment", "Bash", map[string]any{"command": "gh issue comment 4 -b '" + leak + "'"}, 2},
		{"gh api field file", "Bash", map[string]any{"command": "gh api repos/o/r/issues -F body=@body.md"}, 2},
		{"curl data", "Bash", map[string]any{"command": "curl -s -X POST -d '" + leak + "' https://example.test/x"}, 2},
		{"chained", "Bash", map[string]any{"command": "go build ./... && git commit -m '" + leak + "'"}, 2},
		{"mcp send", "mcp__chat__send_message", map[string]any{"channel": "c", "blocks": []any{map[string]any{"text": leak}}}, 2},
		{"web search", "WebSearch", map[string]any{"query": leak}, 2},
		{"clean commit", "Bash", map[string]any{"command": "git commit -m '" + pub + "'"}, 0},
		{"clean pr file", "Bash", map[string]any{"command": "gh pr create --body-file pub.md"}, 0},
		{"mcp read only", "mcp__chat__search_messages", map[string]any{"query": leak}, 0},
		{"not outbound", "Bash", map[string]any{"command": "echo '" + leak + "' > /tmp/x"}, 0},
		{"other tool", "Write", map[string]any{"file_path": "a", "content": leak}, 0},
		{"missing body file", "Bash", map[string]any{"command": "gh pr create --body-file nope.md"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errs := runIn(t, proj, payload(t, proj, tc.tool, tc.input), "guard", "airlock")
			if code != tc.want {
				t.Fatalf("exit %d, want %d: %s", code, tc.want, errs)
			}
			if tc.want == 0 && out+errs != "" {
				t.Fatalf("clean must be silent: %q", out+errs)
			}
			if tc.want == 2 {
				if !strings.Contains(errs, "plan.md") || strings.Contains(errs, "rotate the credentials") {
					t.Fatalf("message must name the note path and never its text: %q", errs)
				}
			}
		})
	}
}

func TestAirlockEdgeCases(t *testing.T) {
	proj, _ := guarded(t)
	leakCmd := payload(t, proj, "Bash", map[string]any{"command": "git commit -m '" + leakText() + "'"})
	t.Run("warn mode", func(t *testing.T) {
		t.Setenv("GITINCOGNITO_AIRLOCK_MODE", "warn")
		code, _, errs := runIn(t, proj, leakCmd, "guard", "airlock")
		if code != 0 || !strings.Contains(errs, "warning") {
			t.Fatalf("warn must report and pass: %d %q", code, errs)
		}
	})
	t.Run("oversize fails closed", func(t *testing.T) {
		t.Setenv("GITINCOGNITO_GUARD_STDIN_MAX_KB", "1")
		big := payload(t, proj, "Bash", map[string]any{"command": "git commit -m '" + strings.Repeat("x", 8000) + "'"})
		code, _, errs := runIn(t, proj, big, "guard", "airlock")
		if code != 2 || !strings.Contains(errs, "size cap") {
			t.Fatalf("got %d %q", code, errs)
		}
	})
	t.Run("malformed payload", func(t *testing.T) {
		if code, _, _ := runIn(t, proj, "{nope", "guard", "airlock"); code != 1 {
			t.Fatalf("got %d, want 1", code)
		}
	})
	t.Run("block word", func(t *testing.T) {
		if code, out, _ := runIn(t, proj, "", "guard", "words", "add", "codename-x"); code != 0 {
			t.Fatal(out)
		}
		p := payload(t, proj, "Bash", map[string]any{"command": "gh pr comment 1 -b 'ship codename-x soon'"})
		code, _, errs := runIn(t, proj, p, "guard", "airlock")
		if code != 2 || strings.Contains(errs, "codename-x") {
			t.Fatalf("got %d %q", code, errs)
		}
	})
}

func TestInstallAirlock(t *testing.T) {
	_, _, proj := linked(t)
	settings := filepath.Join(proj, ".claude", "settings.local.json")
	code, _, errs := runIn(t, proj, "", "guard", "install", "--airlock", "--print")
	if code != 0 || !strings.Contains(errs, "PreToolUse") {
		t.Fatalf("print must show the entry: %d %q", code, errs)
	}
	if _, err := os.Stat(settings); err == nil {
		t.Fatal("--print must not write")
	}
	write(t, proj, ".claude/settings.local.json", `{"permissions":{"allow":["Bash(ls)"]}}`)
	for i := 0; i < 2; i++ {
		if code, _, errs := runIn(t, proj, "", "guard", "install", "--airlock"); code != 0 {
			t.Fatal(errs)
		}
	}
	b, _ := os.ReadFile(settings)
	var got struct {
		Permissions map[string]any
		Hooks       struct{ PreToolUse []struct{ Matcher string } }
	}
	if err := json.Unmarshal(b, &got); err != nil || got.Permissions == nil || len(got.Hooks.PreToolUse) != 1 {
		t.Fatalf("want one entry and kept settings: %s", b)
	}
	if !strings.Contains(string(b), " guard airlock") {
		t.Fatal("command missing")
	}
	home, _ := os.UserHomeDir()
	if code, _, _ := runIn(t, proj, "", "guard", "install", "--airlock", "--settings", filepath.Join(home, ".claude", "settings.json")); code != 1 {
		t.Fatal("global settings must be refused")
	}
}
