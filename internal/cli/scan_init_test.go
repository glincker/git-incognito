package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

type initScanOut struct {
	DryRun     bool `json:"dry_run"`
	Candidates []struct {
		Path, State, Kind, Suggestion string
	} `json:"candidates"`
}

func scanRepoFixture(t *testing.T) (home, proj string) {
	t.Helper()
	home = testutil.Setup(t)
	// A global ignore file on the developer machine would hide fixture files.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	remote := testutil.BareRemote(t)
	proj = testutil.Project(t, "demo")
	if code, out := run(t, proj, "init", "--remote", remote); code != 0 {
		t.Fatal(out)
	}
	write(t, proj, "notes/idea.md", "private idea\n")
	write(t, proj, "plans/q3/plan.md", "roadmap\n")
	write(t, proj, "CLAUDE.local.md", "local rules\n")
	write(t, proj, ".claude/settings.local.json", "{}\n")
	write(t, proj, ".cursor/rules/mine.mdc", "rule\n")
	write(t, proj, "src/main.go", "package main\n")
	write(t, proj, "docs/readme.md", "public\n")
	write(t, proj, "AGENTS.md", "shared agent file\n")
	testutil.Git(t, proj, "add", "AGENTS.md", "src", "docs")
	commit(t, proj, "feat: base")
	return
}

func scanJSON(t *testing.T, proj string, extra ...string) initScanOut {
	t.Helper()
	args := append([]string{"init", "--scan", "--json"}, extra...)
	code, out := run(t, proj, args...)
	if code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	var s initScanOut
	if err := json.Unmarshal([]byte(strings.SplitN(out, "\n", 2)[0]), &s); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return s
}

func TestScanListsRightCandidates(t *testing.T) {
	_, proj := scanRepoFixture(t)
	got := map[string]string{}
	for _, c := range scanJSON(t, proj).Candidates {
		got[c.Path] = c.State + "/" + c.Kind
		if c.Suggestion == "" {
			t.Fatalf("no suggestion for %s", c.Path)
		}
	}
	want := map[string]string{
		"notes": "untracked/folder", "plans": "untracked/folder",
		"CLAUDE.local.md": "untracked/file", ".claude/settings.local.json": "untracked/file",
		".cursor/rules": "untracked/file", "AGENTS.md": "tracked/file",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s: got %q want %q (all: %v)", k, got[k], v, got)
		}
	}
}

func TestScanDryRunWritesNothing(t *testing.T) {
	home, proj := scanRepoFixture(t)
	before := treeDigest(t, proj)
	regBefore, _ := os.ReadFile(filepath.Join(home, "store", "registry.yml"))
	if s := scanJSON(t, proj); !s.DryRun {
		t.Fatal("scan must be a dry run by default")
	}
	if code, out := run(t, proj, "init", "--scan"); code != 0 || !strings.Contains(out, "dry run") {
		t.Fatalf("%d %s", code, out)
	}
	if treeDigest(t, proj) != before {
		t.Fatal("dry run changed the tree")
	}
	if regAfter, _ := os.ReadFile(filepath.Join(home, "store", "registry.yml")); string(regAfter) != string(regBefore) {
		t.Fatal("dry run changed the registry")
	}
}

func TestScanApplyAdoptsOnlyUntracked(t *testing.T) {
	_, proj := scanRepoFixture(t)
	if code, out := run(t, proj, "init", "--scan", "--apply"); code != 0 {
		t.Fatal(out)
	}
	for _, gone := range []string{"notes", "plans"} {
		if adExists(filepath.Join(proj, gone)) {
			t.Fatalf("%s should be adopted away", gone)
		}
	}
	if b := adRead(t, filepath.Join(proj, ".incognito", "notes", "idea.md")); b != "private idea\n" {
		t.Fatalf("notes copy: %q", b)
	}
	if !adExists(filepath.Join(proj, ".incognito", "plans", "q3", "plan.md")) {
		t.Fatal("plans not adopted")
	}
	if adRead(t, filepath.Join(proj, "AGENTS.md")) != "shared agent file\n" {
		t.Fatal("tracked file must never move")
	}
	if testutil.Git(t, proj, "ls-files", "AGENTS.md") == "" {
		t.Fatal("tracked file must stay tracked")
	}
	if adRead(t, filepath.Join(proj, ".claude/settings.local.json")) != "{}\n" {
		t.Fatal("tool config must stay in place")
	}
	if st := testutil.Git(t, proj, "status", "--porcelain"); strings.Contains(st, "settings.local.json") || strings.Contains(st, "mine.mdc") {
		t.Fatalf("untracked config should be excluded: %q", st)
	}
}

func TestScanApplyKeepsFolderWhenPushFails(t *testing.T) {
	home, proj := scanRepoFixture(t)
	testutil.Git(t, filepath.Join(home, "store"), "remote", "set-url", "origin", "/nonexistent/x.git")
	if code, _ := run(t, proj, "init", "--scan", "--apply"); code == 0 {
		t.Fatal("expected failure")
	}
	if !adExists(filepath.Join(proj, "notes", "idea.md")) {
		t.Fatal("original must survive a failed push")
	}
}

func TestApplyNeedsScan(t *testing.T) {
	_, proj := scanRepoFixture(t)
	if code, _ := run(t, proj, "init", "--apply"); code != 1 {
		t.Fatalf("want 1, got %d", code)
	}
}
