package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func TestAdoptToolsPlanThenApply(t *testing.T) {
	_, proj := adoptSetup(t)
	mustWrite(t, filepath.Join(proj, ".cursor/rules/style.mdc"), "S")
	mustWrite(t, filepath.Join(proj, ".claude/commands/ship.md"), "P")
	mustWrite(t, filepath.Join(proj, ".claude/skills/tidy/SKILL.md"), "K")
	mustWrite(t, filepath.Join(proj, ".claude/skills/tidy/ref/a.md"), "R")

	code, out := run(t, proj, "adopt", "--tools", "--json")
	if code != 0 {
		t.Fatal(out)
	}
	var rep struct {
		Schema string `json:"schema"`
		DryRun bool   `json:"dry_run"`
		Items  []struct{ Path, Dest, Status string }
		Next   []string
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err, out)
	}
	if rep.Schema != "git-incognito/adopt-tools/v1" || !rep.DryRun || len(rep.Items) != 3 {
		t.Fatalf("bad plan: %s", out)
	}
	if _, err := os.Stat(filepath.Join(proj, ".cursor/rules/style.mdc")); err != nil {
		t.Fatal("dry run must not touch files")
	}
	if _, err := os.Stat(filepath.Join(proj, ".incognito", "rules", "style.mdc")); err == nil {
		t.Fatal("dry run must not copy")
	}

	code, out = run(t, proj, "adopt", "--tools", "--apply")
	if code != 0 {
		t.Fatal(out)
	}
	if !strings.Contains(out, "adapters apply --tool claude") || !strings.Contains(out, "adapters apply --tool cursor") {
		t.Fatalf("missing next steps: %s", out)
	}
	for _, rel := range []string{"rules/style.mdc", "prompts/ship.md", "skills/tidy/SKILL.md", "skills/tidy/ref/a.md"} {
		if _, err := os.Stat(filepath.Join(proj, ".incognito", filepath.FromSlash(rel))); err != nil {
			t.Fatal(rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(proj, ".cursor/rules/style.mdc")); !os.IsNotExist(err) {
		t.Fatal("original should be gone after a verified push")
	}
	if _, err := os.Stat(filepath.Join(proj, ".claude/skills/tidy")); !os.IsNotExist(err) {
		t.Fatal("empty skill folder should be removed")
	}
}

func TestAdoptToolsSkipsTracked(t *testing.T) {
	_, proj := adoptSetup(t)
	mustWrite(t, filepath.Join(proj, ".roo/rules/team.md"), "T")
	testutil.Git(t, proj, "add", "-f", ".roo")
	code, out := run(t, proj, "adopt", "--tools", "--apply")
	if code != 0 || !strings.Contains(out, "tracked") {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(proj, ".roo/rules/team.md")); err != nil {
		t.Fatal("tracked file must stay")
	}
}

func TestAdoptToolsConflictExits2(t *testing.T) {
	_, proj := adoptSetup(t)
	mustWrite(t, filepath.Join(proj, ".clinerules/a.md"), "NEW")
	mustWrite(t, filepath.Join(proj, ".incognito/rules/a.md"), "OLD")
	code, out := run(t, proj, "adopt", "--tools", "--apply")
	if code != 2 || !strings.Contains(out, "conflict") {
		t.Fatalf("%d %s", code, out)
	}
	b, _ := os.ReadFile(filepath.Join(proj, ".incognito/rules/a.md"))
	if string(b) != "OLD" {
		t.Fatal("existing note was overwritten")
	}
	if _, err := os.Stat(filepath.Join(proj, ".clinerules/a.md")); err != nil {
		t.Fatal("original must stay")
	}
}

func TestAdoptToolsRefusesSymlinkEscape(t *testing.T) {
	_, proj := adoptSetup(t)
	outside := filepath.Join(t.TempDir(), "secret.md")
	mustWrite(t, outside, "X")
	if err := os.MkdirAll(filepath.Join(proj, ".continue/rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(proj, ".continue/rules/x.md")); err != nil {
		t.Skip("symlinks unavailable")
	}
	code, out := run(t, proj, "adopt", "--tools", "--apply")
	if code != 2 || !strings.Contains(out, "outside the project") {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("outside file touched")
	}
}

func TestAdoptToolsKeepsOriginalWhenPushFails(t *testing.T) {
	home := testutil.Setup(t)
	remote := testutil.BareRemote(t)
	proj := testutil.Project(t, "demo")
	run(t, proj, "init", "--remote", remote)
	testutil.Git(t, filepath.Join(home, "store"), "remote", "set-url", "origin", "/nonexistent/x.git")
	mustWrite(t, filepath.Join(proj, ".cursor/rules/a.mdc"), "A")
	if code, _ := run(t, proj, "adopt", "--tools", "--apply"); code == 0 {
		t.Fatal("expected failure")
	}
	if _, err := os.Stat(filepath.Join(proj, ".cursor/rules/a.mdc")); err != nil {
		t.Fatal("original must survive a failed push")
	}
}

func TestAdoptToolsRefusesLinkedSourceFolder(t *testing.T) {
	_, proj := adoptSetup(t)
	outDir := t.TempDir()
	outside := filepath.Join(outDir, "a.md")
	mustWrite(t, outside, "X")
	if err := os.MkdirAll(filepath.Join(proj, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outDir, filepath.Join(proj, ".cursor/rules")); err != nil {
		t.Skip("symlinks unavailable")
	}
	code, out := run(t, proj, "adopt", "--tools", "--apply")
	if code != 2 || !strings.Contains(out, "symlink") {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("file outside the project was touched")
	}
	if _, err := os.Stat(filepath.Join(proj, ".incognito", "rules", "a.md")); err == nil {
		t.Fatal("outside file must not be copied into the notes")
	}
}
