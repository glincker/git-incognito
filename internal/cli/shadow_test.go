package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

type chk struct {
	Name, Level, Detail string
}

func doctorChecks(t *testing.T, proj, name string) []chk {
	t.Helper()
	_, out := run(t, proj, "doctor", "--json")
	var all []chk
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &all); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var mine []chk
	for _, k := range all {
		if k.Name == name {
			mine = append(mine, k)
		}
	}
	return mine
}

func TestDoctorAgentsShadowedMatrix(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"only agents", map[string]string{"AGENTS.md": "x\n"}, "ok"},
		{"only claude", map[string]string{"CLAUDE.md": "x\n"}, "ok"},
		{"both no import", map[string]string{"AGENTS.md": "x\n", "CLAUDE.local.md": "mine\n"}, "warn"},
		{"both with import", map[string]string{"AGENTS.md": "x\n", "CLAUDE.md": "see\n@AGENTS.md\n"}, "ok"},
		{"link pointer only", map[string]string{"AGENTS.md": "x\n", "CLAUDE.local.md": "pointer\n"}, "warn"},
		{"nested claude dir", map[string]string{"AGENTS.md": "x\n", ".claude/CLAUDE.md": "mine\n"}, "warn"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, proj := adNotesProj(t)
			t.Setenv("HOME", t.TempDir())
			t.Setenv("USERPROFILE", os.Getenv("HOME"))
			// link already writes a CLAUDE.local.md pointer, start from a clean slate.
			_ = os.Remove(filepath.Join(proj, "CLAUDE.local.md"))
			for f, b := range tc.files {
				adPut(t, filepath.Join(proj, f), b)
			}
			got := doctorChecks(t, proj, "agents-shadowed")
			if len(got) != 1 || got[0].Level != tc.want {
				t.Fatalf("got %+v want %s", got, tc.want)
			}
			if tc.want == "warn" && !strings.Contains(got[0].Detail, "@AGENTS.md") {
				t.Fatalf("no fix in detail: %q", got[0].Detail)
			}
		})
	}
}

func TestDoctorAgentsShadowedParentDir(t *testing.T) {
	home := testutil.Setup(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	remote := testutil.BareRemote(t)
	repo := testutil.Project(t, "mono")
	sub := filepath.Join(repo, "svc")
	adPut(t, filepath.Join(sub, "keep"), "x")
	adPut(t, filepath.Join(repo, "AGENTS.md"), "x\n")
	adPut(t, filepath.Join(repo, "CLAUDE.md"), "mine\n")
	_ = home
	if code, out := run(t, sub, "init", "--remote", remote); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, sub, "link"); code != 0 {
		t.Fatal(out)
	}
	got := doctorChecks(t, sub, "agents-shadowed")
	if len(got) != 1 || got[0].Level != "warn" {
		t.Fatalf("parent shadow missed: %+v", got)
	}
}

func TestDoctorSettingsBothModeAndReadOnly(t *testing.T) {
	_, proj := adNotesProj(t)
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	adPut(t, filepath.Join(proj, "AGENTS.md"), "x\n")
	adPut(t, filepath.Join(proj, "CLAUDE.local.md"), "mine\n")
	settings := filepath.Join(h, ".claude", "settings.json")
	body := `{"pluginConfigs":{"cc-plugin-agents-md@builtin":{"options":{"instructionFiles":"claude-md-and-agents-md"}}}}`
	adPut(t, settings, body)
	if got := doctorChecks(t, proj, "agents-shadowed"); len(got) != 1 || got[0].Level != "ok" {
		t.Fatalf("both mode ignored: %+v", got)
	}
	if adRead(t, settings) != body {
		t.Fatal("settings were modified")
	}
	adPut(t, settings, "{not json")
	if got := doctorChecks(t, proj, "agents-shadowed"); got[0].Level != "warn" {
		t.Fatalf("bad settings must not hide the warning: %+v", got)
	}
}

func TestDoctorOverrideShadows(t *testing.T) {
	_, proj := adNotesProj(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	adPut(t, filepath.Join(proj, "AGENTS.md"), "team\n")
	testutil.Git(t, proj, "add", "AGENTS.md")
	testutil.Git(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-m", "x")
	if got := doctorChecks(t, proj, "override-shadows"); got[0].Level != "ok" {
		t.Fatalf("before apply: %+v", got)
	}
	if code, out := run(t, proj, "adapters", "apply", "--tool", "codex"); code != 0 {
		t.Fatal(out)
	}
	if got := doctorChecks(t, proj, "override-shadows"); got[0].Level != "warn" {
		t.Fatalf("after apply: %+v", got)
	}
}

func TestClaudeBlockImportsTrackedAgents(t *testing.T) {
	_, proj := adNotesProj(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	local := filepath.Join(proj, "CLAUDE.local.md")
	adPut(t, local, "my own notes\n")
	adPut(t, filepath.Join(proj, "AGENTS.md"), "team\n")
	testutil.Git(t, proj, "add", "AGENTS.md")
	testutil.Git(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-m", "x")

	apply := func(args ...string) {
		t.Helper()
		a := append([]string{"adapters", "apply", "--tool", "claude"}, args...)
		if code, out := run(t, proj, a...); code != 0 {
			t.Fatal(out)
		}
	}
	apply()
	first := adRead(t, local)
	if !strings.HasPrefix(first, "my own notes\n") || strings.Count(first, "@AGENTS.md") != 1 {
		t.Fatalf("block: %q", first)
	}
	apply()
	if adRead(t, local) != first {
		t.Fatal("second apply changed the file")
	}
	if got := doctorChecks(t, proj, "agents-shadowed"); got[0].Level != "ok" {
		t.Fatalf("import not seen: %+v", got)
	}
	apply("--keep-agents-md=false")
	off := adRead(t, local)
	if strings.Contains(off, "@AGENTS.md") || !strings.HasPrefix(off, "my own notes\n") {
		t.Fatalf("off: %q", off)
	}
	if _, out := run(t, proj, "adapters", "status", "--json"); !strings.Contains(out, `"shadowing"`) || !strings.Contains(out, "agents-shadowed") {
		t.Fatalf("status lacks shadowing: %s", out)
	}
}

func TestClaudeBlockNoImportWithoutTrackedAgents(t *testing.T) {
	_, proj := adNotesProj(t)
	adPut(t, filepath.Join(proj, "AGENTS.md"), "untracked\n")
	if code, out := run(t, proj, "adapters", "apply", "--tool", "claude"); code != 0 {
		t.Fatal(out)
	}
	if b, _ := os.ReadFile(filepath.Join(proj, "CLAUDE.local.md")); strings.Contains(string(b), "@AGENTS.md") {
		t.Fatal("import added for untracked AGENTS.md")
	}
}
