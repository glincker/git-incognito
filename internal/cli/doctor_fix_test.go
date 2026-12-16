package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glincker/git-incognito/internal/project"
)

func TestDoctorFixDryRunChangesNothing(t *testing.T) {
	_, _, proj := linked(t)
	if err := project.RemoveExclude(proj, ".incognito/"); err != nil {
		t.Fatal(err)
	}
	code, out := run(t, proj, "doctor", "--fix", "--dry-run", "--json")
	if code != 0 || !contains(out, `"dry_run":true`) || !contains(out, `"status":"planned"`) {
		t.Fatalf("%d %s", code, out)
	}
	if code, _ := run(t, proj, "doctor"); code != 2 {
		t.Fatalf("dry run must not fix the exclude, doctor exit %d", code)
	}
}

func TestDoctorFixRepairsExcludeHooksAndIndexIdempotently(t *testing.T) {
	home, _, proj := linked(t)
	writeNote(t, proj, "plan.md", strings.Repeat("private roadmap text ", 40))
	if err := project.RemoveExclude(proj, ".incognito/"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "guard"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "guard", "demo.json"), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := run(t, proj, "doctor", "--fix", "--json")
	if code != 0 || !contains(out, `"status":"applied"`) || contains(out, `"status":"failed"`) {
		t.Fatalf("%d %s", code, out)
	}
	if !contains(out, `"backup"`) {
		t.Fatalf("expected a backup of the corrupt index: %s", out)
	}
	if code, out := run(t, proj, "doctor"); code != 0 || contains(out, "[fail]") {
		t.Fatalf("after fix: %d %s", code, out)
	}
	_, out = run(t, proj, "doctor", "--fix", "--json")
	if contains(out, `"status":"applied"`) || contains(out, `"status":"planned"`) {
		t.Fatalf("second run must change nothing: %s", out)
	}
}

func TestDoctorFixClearsStaleJournalAndLockKeepsNotes(t *testing.T) {
	home, _, proj := linked(t)
	writeNote(t, proj, "keep.md", "do not lose me")
	gd, err := filepath.EvalSymlinks(filepath.Join(proj, ".incognito"))
	if err != nil {
		t.Fatal(err)
	}
	gitFile, _ := os.ReadFile(filepath.Join(gd, ".git"))
	gitdir := strings.TrimSpace(strings.TrimPrefix(string(gitFile), "gitdir:"))
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(gd, gitdir)
	}
	jp := filepath.Join(gitdir, "gi-merge-journal.json")
	if err := os.WriteFile(jp, []byte(`{"phase":"merging"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	lp := filepath.Join(home, "state", "demo.lock")
	if err := os.WriteFile(lp, []byte("999999999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(lp, old, old)
	if code, out := run(t, proj, "doctor", "--fix"); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(jp); !os.IsNotExist(err) {
		t.Fatalf("journal still there: %v", err)
	}
	if _, err := os.Stat(lp); !os.IsNotExist(err) {
		t.Fatalf("lock still there: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(proj, ".incognito", "keep.md")); err != nil || string(b) != "do not lose me" {
		t.Fatalf("note changed: %v %q", err, b)
	}
}

func TestDoctorFixReportsMissingProjectFolderWithoutRemovingIt(t *testing.T) {
	_, _, proj := linked(t)
	if err := os.Rename(proj, proj+"-moved"); err != nil {
		t.Fatal(err)
	}
	cwd := proj + "-moved"
	_, out := run(t, t.TempDir(), "doctor", "--fix", "--json")
	if !contains(out, `"status":"report"`) || !contains(out, `"name":"path"`) {
		t.Fatalf("%s", out)
	}
	if _, err := os.Stat(filepath.Join(cwd, ".incognito")); err != nil {
		t.Fatalf("notes folder was touched: %v", err)
	}
}
