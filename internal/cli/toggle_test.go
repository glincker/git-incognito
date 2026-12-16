package cli_test

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

// treeDigest lists every path under proj (links by target, files by hash),
// plus the local exclude file, skipping git internals.
func treeDigest(t *testing.T, proj string) string {
	t.Helper()
	var rows []string
	_ = filepath.WalkDir(proj, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == proj {
			return nil
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(proj, p)
		switch {
		case d.Type()&os.ModeSymlink != 0:
			l, _ := os.Readlink(p)
			rows = append(rows, "L "+rel+" -> "+l)
		case d.IsDir():
			rows = append(rows, "D "+rel)
		default:
			b, _ := os.ReadFile(p)
			fi, _ := d.Info()
			rows = append(rows, fmt.Sprintf("F %s %v %x", rel, fi.Mode().Perm(), sha256.Sum256(b)))
		}
		return nil
	})
	rows = append(rows, "X "+adExclude(t, proj))
	sort.Strings(rows)
	return strings.Join(rows, "\n")
}

func applyAdapters(t *testing.T, proj string) {
	t.Helper()
	if code, out := run(t, proj, "adapters", "apply", "--tool", "claude", "--tool", "cursor"); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, proj, "sync"); code != 0 {
		t.Fatal(out)
	}
}

func TestOffOnRoundTripIsByteIdentical(t *testing.T) {
	_, proj := adNotesProj(t)
	// Own text around the pointer block must come back in the same place.
	adPut(t, filepath.Join(proj, "CLAUDE.local.md"), "mine first\n")
	run(t, proj, "link")
	adPut(t, filepath.Join(proj, "CLAUDE.local.md"), adRead(t, filepath.Join(proj, "CLAUDE.local.md"))+"mine last\n")
	applyAdapters(t, proj)
	before := treeDigest(t, proj)

	code, out := run(t, proj, "off")
	if code != 0 {
		t.Fatal(out)
	}
	if adExists(filepath.Join(proj, ".claude/commands/review.md")) || adExists(filepath.Join(proj, ".claude/skills/deploy")) {
		t.Fatal("generated files should be gone while hidden")
	}
	if strings.Contains(adRead(t, filepath.Join(proj, "CLAUDE.local.md")), ".incognito") {
		t.Fatal("pointer block should be gone while hidden")
	}
	if !adExists(filepath.Join(proj, ".incognito", "rules", "style.md")) {
		t.Fatal("notes must stay untouched")
	}
	if code, out := run(t, proj, "off"); code != 0 || !strings.Contains(out, "already") {
		t.Fatalf("second off must be a no-op: %d %s", code, out)
	}
	if code, out := run(t, proj, "on"); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, proj, "on"); code != 0 || !strings.Contains(out, "already") {
		t.Fatalf("second on must be a no-op: %d %s", code, out)
	}
	if after := treeDigest(t, proj); after != before {
		t.Fatalf("tree changed by off then on:\n--- before\n%s\n--- after\n%s", before, after)
	}
}

func TestOffRefusesDirtyNotesUnlessForced(t *testing.T) {
	_, proj := adNotesProj(t)
	applyAdapters(t, proj)
	writeNote(t, proj, "draft.md", "unsynced")
	before := treeDigest(t, proj)
	if code, _ := run(t, proj, "off"); code != 2 {
		t.Fatalf("want 2, got %d", code)
	}
	if treeDigest(t, proj) != before {
		t.Fatal("a refused off must change nothing")
	}
	if code, out := run(t, proj, "off", "--force"); code != 0 {
		t.Fatal(out)
	}
	if b := adRead(t, filepath.Join(proj, ".incognito", "draft.md")); b != "unsynced" {
		t.Fatal("force must never touch note content")
	}
}

func TestStatusAndDoctorReportHidden(t *testing.T) {
	_, proj := adNotesProj(t)
	applyAdapters(t, proj)
	if _, out := run(t, proj, "status", "--json"); strings.Contains(out, `"hidden"`) {
		t.Fatalf("visible project must not report hidden: %s", out)
	}
	run(t, proj, "off")
	if _, out := run(t, proj, "status", "--json"); !strings.Contains(out, `"hidden":true`) {
		t.Fatalf("status: %s", out)
	}
	if _, out := run(t, proj, "status"); !strings.Contains(out, "hidden=true") {
		t.Fatalf("status text: %s", out)
	}
	if _, out := run(t, proj, "doctor"); !strings.Contains(out, "hidden") {
		t.Fatalf("doctor: %s", out)
	}
	run(t, proj, "on")
	if _, out := run(t, proj, "status", "--json"); strings.Contains(out, `"hidden"`) {
		t.Fatalf("status after on: %s", out)
	}
}

func TestGuardAndSyncKeepWorkingWhileHidden(t *testing.T) {
	proj, note := guarded(t)
	if code, out := run(t, proj, "sync"); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, proj, "off"); code != 0 {
		t.Fatal(out)
	}
	write(t, proj, "docs/guide.md", note)
	testutil.Git(t, proj, "add", "docs/guide.md")
	if code, out := run(t, proj, "guard", "check", "--staged"); code != 2 {
		t.Fatalf("guard must still block while hidden: %d %s", code, out)
	}
	writeNote(t, proj, "later.md", "written while hidden")
	if code, out := run(t, proj, "sync"); code != 0 {
		t.Fatal(out)
	}
	if _, out := run(t, proj, "status", "--json"); !strings.Contains(out, `"ahead":0`) {
		t.Fatalf("sync should push while hidden: %s", out)
	}
}

func TestOnRefusesForeignFileAndStaysHidden(t *testing.T) {
	_, proj := adNotesProj(t)
	applyAdapters(t, proj)
	run(t, proj, "off")
	foreign := filepath.Join(proj, ".claude", "commands", "review.md")
	adPut(t, foreign, "my own command\n")
	if code, _ := run(t, proj, "on"); code != 2 {
		t.Fatalf("want 2, got %d", code)
	}
	if adRead(t, foreign) != "my own command\n" {
		t.Fatal("foreign file must not be overwritten")
	}
	if _, out := run(t, proj, "status", "--json"); !strings.Contains(out, `"hidden":true`) {
		t.Fatalf("a refused on stays hidden: %s", out)
	}
}

func TestOffProjectFlag(t *testing.T) {
	_, proj := adNotesProj(t)
	applyAdapters(t, proj)
	if code, out := run(t, t.TempDir(), "off", "--project", proj); code != 0 {
		t.Fatal(out)
	}
	if adExists(filepath.Join(proj, ".claude/commands/review.md")) {
		t.Fatal("--project must hide the named project")
	}
}
