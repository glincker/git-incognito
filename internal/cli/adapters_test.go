package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func adPut(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func adRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func adExists(path string) bool { _, err := os.Lstat(path); return err == nil }

// adNotesProj returns a linked project with a small private library.
func adNotesProj(t *testing.T) (home, proj string) {
	home, _, proj = linked(t)
	n := filepath.Join(proj, ".incognito")
	adPut(t, filepath.Join(n, "rules", "style.md"), "Prefer small functions.\n")
	adPut(t, filepath.Join(n, "prompts", "review.md"), "Review the diff.\n")
	adPut(t, filepath.Join(n, "skills", "deploy", "SKILL.md"), "---\nname: deploy\ndescription: ship it\n---\nSteps.\n")
	return
}

func adExclude(t *testing.T, proj string) string {
	return adRead(t, filepath.Join(proj, ".git", "info", "exclude"))
}

func TestAdaptersApplyIdempotent(t *testing.T) {
	_, proj := adNotesProj(t)
	for i := 0; i < 2; i++ {
		if code, out := run(t, proj, "adapters", "apply", "--tool", "claude", "--tool", "cursor"); code != 0 {
			t.Fatalf("run %d: %d %s", i, code, out)
		}
	}
	if got := adRead(t, filepath.Join(proj, ".claude/skills/deploy/SKILL.md")); !strings.Contains(got, "ship it") {
		t.Fatalf("skill not linked: %q", got)
	}
	if got := adRead(t, filepath.Join(proj, ".claude/commands/review.md")); got != "Review the diff.\n" {
		t.Fatalf("command: %q", got)
	}
	mdc := adRead(t, filepath.Join(proj, ".cursor/rules/style.mdc"))
	if !strings.HasPrefix(mdc, "---\n") || !strings.Contains(mdc, "alwaysApply: true") || !strings.Contains(mdc, "Prefer small") {
		t.Fatalf("mdc: %q", mdc)
	}
	if !strings.Contains(adRead(t, filepath.Join(proj, "CLAUDE.local.md")), "adapter:claude:start") {
		t.Fatal("pointer block missing")
	}
	ex := adExclude(t, proj)
	for _, want := range []string{"/.claude/skills/deploy", "/.cursor/rules/style.mdc", "/.claude/rules/style.md"} {
		if strings.Count(ex, want+"\n") != 1 {
			t.Fatalf("exclude %s count != 1:\n%s", want, ex)
		}
	}
	if out := testutil.Git(t, proj, "status", "--porcelain"); out != "" {
		t.Fatalf("project not clean: %s", out)
	}
	_, out := run(t, proj, "adapters", "apply", "--tool", "claude", "--json")
	if strings.Contains(out, `"action":"create"`) || strings.Contains(out, `"action":"update"`) {
		t.Fatalf("not idempotent: %s", out)
	}
}

func TestAdaptersRefusals(t *testing.T) {
	cases := []struct {
		name, tool, path string
		tracked          bool
	}{
		{"tracked file", "cursor", ".cursor/rules/style.mdc", true},
		{"unmanaged file", "codex", "AGENTS.override.md", false},
		{"unmanaged link target", "claude", ".claude/rules/style.md", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, proj := adNotesProj(t)
			abs := filepath.Join(proj, tc.path)
			adPut(t, abs, "mine\n")
			if tc.tracked {
				testutil.Git(t, proj, "add", "-f", tc.path)
				testutil.Git(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "x")
			}
			code, out := run(t, proj, "adapters", "apply", "--tool", tc.tool)
			if code != 2 {
				t.Fatalf("want exit 2, got %d: %s", code, out)
			}
			if adRead(t, abs) != "mine\n" {
				t.Fatal("file was modified")
			}
			if tc.tool == "claude" && adExists(filepath.Join(proj, ".claude/skills")) {
				t.Fatal("partial write on refusal")
			}
		})
	}
}

func TestAdaptersDryRunWritesNothing(t *testing.T) {
	home, proj := adNotesProj(t)
	before := adExclude(t, proj)
	if code, out := run(t, proj, "adapters", "apply", "--dry-run", "--tool", "claude"); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	if adExists(filepath.Join(proj, ".claude")) || adExists(filepath.Join(proj, "AGENTS.override.md")) {
		t.Fatal("dry run wrote targets")
	}
	if adExclude(t, proj) != before {
		t.Fatal("dry run touched exclude")
	}
	if adExists(filepath.Join(home, "state")) && adExists(filepath.Join(home, "state", "demo.adapters.json")) {
		t.Fatal("dry run wrote manifest")
	}
}

func TestAdaptersRemoveOnlyManaged(t *testing.T) {
	_, proj := adNotesProj(t)
	if code, out := run(t, proj, "adapters", "apply", "--tool", "claude", "--tool", "cursor"); code != 0 {
		t.Fatal(out)
	}
	mine := filepath.Join(proj, ".claude/rules/mine.md")
	adPut(t, mine, "keep\n")
	edited := filepath.Join(proj, ".cursor/rules/style.mdc")
	adPut(t, edited, "hand edited\n")
	if code, out := run(t, proj, "adapters", "remove"); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	if !adExists(mine) || !adExists(edited) {
		t.Fatal("removed a file this tool did not create or that was edited")
	}
	for _, p := range []string{".claude/skills/deploy", ".claude/commands/review.md", ".claude/rules/style.md"} {
		if adExists(filepath.Join(proj, p)) {
			t.Fatalf("%s still present", p)
		}
	}
	if adExists(filepath.Join(proj, "CLAUDE.local.md")) && strings.Contains(adRead(t, filepath.Join(proj, "CLAUDE.local.md")), "adapter:claude") {
		t.Fatal("pointer block not stripped")
	}
	if strings.Contains(adExclude(t, proj), "/.claude/skills/deploy") {
		t.Fatal("exclude entry kept")
	}
}

func TestAdaptersCodexSizeCap(t *testing.T) {
	_, proj := adNotesProj(t)
	adPut(t, filepath.Join(proj, ".incognito/rules/big.md"), strings.Repeat("x", 33*1024))
	code, out := run(t, proj, "adapters", "apply", "--tool", "codex")
	if code != 2 || !strings.Contains(out, "32768 byte limit") {
		t.Fatalf("%d %s", code, out)
	}
	if adExists(filepath.Join(proj, "AGENTS.override.md")) {
		t.Fatal("file written over the cap")
	}
	os.Remove(filepath.Join(proj, ".incognito/rules/big.md"))
	if code, out := run(t, proj, "adapters", "apply", "--tool", "codex"); code != 0 {
		t.Fatal(out)
	}
	if !strings.Contains(adRead(t, filepath.Join(proj, "AGENTS.override.md")), "Prefer small functions.") {
		t.Fatal("rules not assembled")
	}
}

func TestAdaptersUserTOML(t *testing.T) {
	home, proj := adNotesProj(t)
	adPut(t, filepath.Join(home, "adapters", "mytool.toml"), `id = "mytool"
name = "My Tool"
status = "experimental"

[[target]]
source = "prompts"
path = ".mytool/prompts/{file}"
`)
	code, out := run(t, proj, "adapters", "list", "--json")
	if code != 0 || !strings.Contains(out, `"id":"mytool"`) {
		t.Fatalf("%d %s", code, out)
	}
	if code, out := run(t, proj, "adapters", "apply", "--tool", "mytool"); code != 0 {
		t.Fatal(out)
	}
	if adRead(t, filepath.Join(proj, ".mytool/prompts/review.md")) != "Review the diff.\n" {
		t.Fatal("user adapter not applied")
	}
	// experimental adapters are skipped unless named
	if code, _ := run(t, proj, "adapters", "apply", "--dry-run"); code != 0 {
		t.Fatal("default apply failed")
	}
}

func TestAdaptersInvalidTOML(t *testing.T) {
	cases := map[string]string{
		"bad syntax":  "id = \n",
		"unknown key": "id = \"x\"\nname = \"X\"\nstatus = \"stable\"\ncolor = \"red\"\n[[target]]\nsource = \"rules\"\npath = \"a/{file}\"\n",
		"bad status":  "id = \"x\"\nname = \"X\"\nstatus = \"maybe\"\n[[target]]\nsource = \"rules\"\npath = \"a/{file}\"\n",
		"escape path": "id = \"x\"\nname = \"X\"\nstatus = \"stable\"\n[[target]]\nsource = \"rules\"\npath = \"../a/{file}\"\n",
		"no template": "id = \"x\"\nname = \"X\"\nstatus = \"stable\"\n[[target]]\nsource = \"rules\"\npath = \"a/b.md\"\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			home, proj := adNotesProj(t)
			adPut(t, filepath.Join(home, "adapters", "bad.toml"), body)
			code, out := run(t, proj, "adapters", "list")
			if code != 1 || !strings.Contains(out, "bad.toml") {
				t.Fatalf("%d %s", code, out)
			}
		})
	}
}

func TestAdaptersSymlinkEscapeRefused(t *testing.T) {
	t.Run("source entry", func(t *testing.T) {
		testutil.NeedsSymlinks(t)
		_, proj := adNotesProj(t)
		outside := filepath.Join(t.TempDir(), "secret.md")
		adPut(t, outside, "secret\n")
		if err := os.Symlink(outside, filepath.Join(proj, ".incognito/rules/evil.md")); err != nil {
			t.Fatal(err)
		}
		code, out := run(t, proj, "adapters", "apply", "--tool", "cursor")
		if code != 2 || !strings.Contains(out, "escapes the project") {
			t.Fatalf("%d %s", code, out)
		}
		if adExists(filepath.Join(proj, ".cursor")) {
			t.Fatal("wrote despite escape")
		}
	})
	t.Run("target parent", func(t *testing.T) {
		testutil.NeedsSymlinks(t)
		_, proj := adNotesProj(t)
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(proj, ".cursor")); err != nil {
			t.Fatal(err)
		}
		code, out := run(t, proj, "adapters", "apply", "--tool", "cursor")
		if code != 2 || !strings.Contains(out, "symlink") {
			t.Fatalf("%d %s", code, out)
		}
		if ents, _ := os.ReadDir(outside); len(ents) != 0 {
			t.Fatal("wrote outside the project")
		}
	})
}

func TestAdaptersJSONSchema(t *testing.T) {
	_, proj := adNotesProj(t)
	for _, args := range [][]string{
		{"adapters", "list"}, {"adapters", "layout"}, {"adapters", "apply", "--tool", "claude"},
		{"adapters", "status"}, {"adapters", "remove", "--tool", "claude"},
	} {
		code, out := run(t, proj, append(args, "--json")...)
		if code != 0 {
			t.Fatalf("%v: %d %s", args, code, out)
		}
		var v struct {
			Schema string `json:"schema"`
			OK     bool   `json:"ok"`
		}
		if err := json.Unmarshal([]byte(out), &v); err != nil || v.Schema != "git-incognito/adapters/v1" || !v.OK {
			t.Fatalf("%v: bad json %q: %v", args, out, err)
		}
	}
	// a conflict reports ok=false and code 2 in the same schema
	adPut(t, filepath.Join(proj, "AGENTS.override.md"), "mine\n")
	code, out := run(t, proj, "adapters", "apply", "--tool", "codex", "--json")
	var v struct {
		Schema string `json:"schema"`
		OK     bool   `json:"ok"`
		Code   int    `json:"code"`
	}
	if err := json.Unmarshal([]byte(out), &v); code != 2 || err != nil || v.OK || v.Code != 2 || v.Schema == "" {
		t.Fatalf("%d %s %v", code, out, err)
	}
}

func TestAdaptersStatusDetectsDrift(t *testing.T) {
	_, proj := adNotesProj(t)
	if code, out := run(t, proj, "adapters", "apply", "--tool", "cursor"); code != 0 {
		t.Fatal(out)
	}
	adPut(t, filepath.Join(proj, ".cursor/rules/style.mdc"), "changed\n")
	if code, out := run(t, proj, "adapters", "status"); code != 2 || !strings.Contains(out, "modified") {
		t.Fatalf("%d %s", code, out)
	}
}

func TestAdaptersPruneStale(t *testing.T) {
	_, proj := adNotesProj(t)
	if code, out := run(t, proj, "adapters", "apply", "--tool", "claude"); code != 0 {
		t.Fatal(out)
	}
	os.Remove(filepath.Join(proj, ".incognito/prompts/review.md"))
	if code, out := run(t, proj, "adapters", "apply", "--tool", "claude"); code != 0 {
		t.Fatal(out)
	}
	if adExists(filepath.Join(proj, ".claude/commands/review.md")) {
		t.Fatal("stale link kept")
	}
}

func TestAdaptersDevcontainerLinksPrivateConfig(t *testing.T) {
	_, proj := adNotesProj(t)
	adPut(t, filepath.Join(proj, ".incognito", "devcontainer", "mine", "devcontainer.json"), "{\"name\":\"mine\"}\n")
	if code, out := run(t, proj, "adapters", "apply", "--tool", "devcontainer"); code != 0 {
		t.Fatal(out)
	}
	if got := adRead(t, filepath.Join(proj, ".devcontainer/mine/devcontainer.json")); !strings.Contains(got, "mine") {
		t.Fatalf("config not linked: %q", got)
	}
	if !strings.Contains(adExclude(t, proj), ".devcontainer/mine") {
		t.Fatalf("link must be git-excluded: %q", adExclude(t, proj))
	}
	if code, out := run(t, proj, "adapters", "remove", "--tool", "devcontainer"); code != 0 {
		t.Fatal(out)
	}
	if adExists(filepath.Join(proj, ".devcontainer/mine")) {
		t.Fatal("remove must delete the link")
	}
}

func TestAdaptersExperimentalLayouts(t *testing.T) {
	_, proj := adNotesProj(t)
	if code, out := run(t, proj, "adapters", "apply", "--tool", "continue", "--tool", "cline", "--tool", "roo", "--tool", "zed", "--tool", "junie", "--tool", "kilo", "--tool", "augment", "--tool", "amazonq", "--tool", "kiro"); code != 0 {
		t.Fatalf("apply: %d %s", code, out)
	}
	for _, p := range []string{".continue/rules/style.md", ".clinerules/style.md", ".roo/rules/style.md", ".junie/rules/style.md", ".kilocode/rules/style.md", ".augment/rules/style.md", ".amazonq/rules/style.md", ".kiro/steering/style.md"} {
		if got := adRead(t, filepath.Join(proj, p)); got != "Prefer small functions.\n" {
			t.Fatalf("%s: %q", p, got)
		}
	}
	rules := adRead(t, filepath.Join(proj, ".rules"))
	if !strings.Contains(rules, "Private rules assembled") || !strings.Contains(rules, "Prefer small") {
		t.Fatalf(".rules: %q", rules)
	}
	ex := adExclude(t, proj)
	for _, want := range []string{"/.continue/rules/style.md", "/.clinerules/style.md", "/.roo/rules/style.md", "/.rules", "/.junie/rules/style.md", "/.kilocode/rules/style.md", "/.augment/rules/style.md", "/.amazonq/rules/style.md", "/.kiro/steering/style.md"} {
		if strings.Count(ex, want+"\n") != 1 {
			t.Fatalf("exclude %s count != 1:\n%s", want, ex)
		}
	}
	if out := testutil.Git(t, proj, "status", "--porcelain"); out != "" {
		t.Fatalf("project not clean: %s", out)
	}
	if code, out := run(t, proj, "adapters", "remove", "--tool", "zed", "--tool", "roo"); code != 0 {
		t.Fatalf("remove: %d %s", code, out)
	}
	if adExists(filepath.Join(proj, ".rules")) || adExists(filepath.Join(proj, ".roo/rules/style.md")) {
		t.Fatal("managed files not removed")
	}
}

func TestAdaptersScaffoldDevcontainer(t *testing.T) {
	testutil.NeedsSymlinks(t)
	_, proj := adNotesProj(t)
	file := filepath.Join(proj, ".incognito/devcontainer/mine/devcontainer.json")
	if code, out := run(t, proj, "adapters", "scaffold", "devcontainer", "mine"); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(adRead(t, file)), &v); err != nil || v["image"] == nil {
		t.Fatalf("not valid json with image: %v %v", err, v)
	}
	adPut(t, file, "{\"image\":\"mine\"}\n")
	code, out := run(t, proj, "adapters", "scaffold", "devcontainer", "mine")
	if code != 2 || !strings.Contains(out, "not overwriting") {
		t.Fatalf("want refusal: %d %s", code, out)
	}
	if adRead(t, file) != "{\"image\":\"mine\"}\n" {
		t.Fatal("file was overwritten")
	}
	if code, out := run(t, proj, "adapters", "apply", "--tool", "devcontainer"); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	if !adExists(filepath.Join(proj, ".devcontainer/mine/devcontainer.json")) {
		t.Fatal("link did not resolve")
	}
}

func TestAdaptersScaffoldRejectsBadNames(t *testing.T) {
	_, proj := adNotesProj(t)
	for _, n := range []string{"../x", "a/b", ".hidden", "-x", ""} {
		if code, _ := run(t, proj, "adapters", "scaffold", "devcontainer", n); code == 0 {
			t.Fatalf("accepted %q", n)
		}
	}
	if adExists(filepath.Join(proj, ".incognito/devcontainer")) {
		t.Fatal("wrote something for a bad name")
	}
}

func TestAdaptersApplyDevcontainerKeepsTrackedFiles(t *testing.T) {
	testutil.NeedsSymlinks(t)
	_, proj := adNotesProj(t)
	adPut(t, filepath.Join(proj, ".devcontainer/devcontainer.json"), "{\"image\":\"team\"}\n")
	testutil.Git(t, proj, "add", ".devcontainer")
	testutil.Git(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "team container")
	if code, out := run(t, proj, "adapters", "scaffold", "devcontainer", "mine"); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	if code, out := run(t, proj, "adapters", "apply", "--tool", "devcontainer"); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	if got := adRead(t, filepath.Join(proj, ".devcontainer/devcontainer.json")); got != "{\"image\":\"team\"}\n" {
		t.Fatalf("tracked file changed: %q", got)
	}
	out, _ := exec.Command("git", "-C", proj, "status", "--porcelain").Output()
	if strings.Contains(string(out), ".devcontainer") {
		t.Fatalf("link shows in git status: %s", out)
	}
}
