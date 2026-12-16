package cli_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

type wizardResult struct {
	OK      bool `json:"ok"`
	Applied bool `json:"applied"`
	Plan    []struct{ Tool, Path, State string }
	Hidden  []string
	Hooks   string
	Scan    *struct {
		OK       bool `json:"ok"`
		Findings int
	}
}

func wizardFixture(t *testing.T) string {
	t.Helper()
	testutil.Setup(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	proj := testutil.Project(t, "demo")
	write(t, proj, "AGENTS.md", "shared\n")
	write(t, proj, "CLAUDE.md", "mine\n")
	write(t, proj, ".cursor/rules/a.mdc", "r\n")
	write(t, proj, ".aider.conf.yml", "x: 1\n")
	write(t, proj, ".windsurfrules", "r\n")
	write(t, proj, "src/main.go", "package main\n")
	testutil.Git(t, proj, "add", "AGENTS.md", "src")
	commit(t, proj, "feat: base")
	return proj
}

func TestWizardDryRunChangesNothing(t *testing.T) {
	proj := wizardFixture(t)
	code, out := run(t, proj, "setup", "--dry-run", "--json")
	if code != 0 {
		t.Fatal(out)
	}
	var r wizardResult
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatal(err, out)
	}
	if r.Applied || len(r.Plan) != 5 {
		t.Fatalf("plan=%d applied=%v", len(r.Plan), r.Applied)
	}
	if st := testutil.Git(t, proj, "status", "--porcelain"); !strings.Contains(st, "CLAUDE.md") {
		t.Fatalf("CLAUDE.md should still show as untracked: %s", st)
	}
}

func TestWizardYesHidesAndScans(t *testing.T) {
	proj := wizardFixture(t)
	code, out := run(t, proj, "init", "--wizard", "--yes", "--json")
	if code != 0 {
		t.Fatal(out)
	}
	var r wizardResult
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatal(err, out)
	}
	if !r.Applied || len(r.Hidden) != 4 || r.Scan == nil || !r.Scan.OK {
		t.Fatalf("%+v", r)
	}
	st := testutil.Git(t, proj, "status", "--porcelain")
	for _, p := range []string{"CLAUDE.md", ".cursor", ".aider", ".windsurfrules"} {
		if strings.Contains(st, p) {
			t.Fatalf("%s still visible: %s", p, st)
		}
	}
	if _, err := os.Stat(proj + "/.git/hooks/pre-commit"); err != nil {
		t.Fatal("hook missing")
	}
	// tracked AGENTS.md stays tracked and untouched
	if testutil.Git(t, proj, "ls-files", "AGENTS.md") == "" {
		t.Fatal("AGENTS.md lost")
	}
	// second run is a no-op for hiding
	_, out = run(t, proj, "setup", "--yes", "--json")
	var r2 wizardResult
	_ = json.Unmarshal([]byte(out), &r2)
	if len(r2.Hidden) != 0 {
		t.Fatalf("second run hid %v", r2.Hidden)
	}
}

func TestWizardInteractiveNoDoesNothing(t *testing.T) {
	proj := wizardFixture(t)
	code, out := run(t, proj, "setup")
	if code != 0 || !strings.Contains(out, "not applied") {
		t.Fatal(code, out)
	}
	if st := testutil.Git(t, proj, "status", "--porcelain"); !strings.Contains(st, "CLAUDE.md") {
		t.Fatal("changed without a yes")
	}
}

func TestWizardNeedsGitRepo(t *testing.T) {
	testutil.Setup(t)
	if code, _ := run(t, t.TempDir(), "setup", "--yes"); code == 0 {
		t.Fatal("expected failure outside a repo")
	}
}
