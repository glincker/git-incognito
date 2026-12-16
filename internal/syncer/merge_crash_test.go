package syncer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/glincker/git-incognito/internal/faultinject"
	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/registry"
)

// TestHelperCrashPull is the child: one pull with a crash point armed.
func TestHelperCrashPull(t *testing.T) {
	if !faultinject.InChild() {
		t.Skip("helper process only")
	}
	Pull(os.Getenv("GITINCOGNITO_HOME"), registry.Project{Name: "p", Path: os.Getenv("GI_HELPER_PROJECT"), Branch: "main"}, false)
}

// The crash point is named through the shared variable, so this covers the
// generic path and not only the old GITINCOGNITO_FAILPOINT spelling.
func TestMergeSurvivesCrashAtEveryPoint(t *testing.T) {
	for _, point := range []string{"syncer.after-journal", "syncer.after-merge-start", "syncer.after-resolve"} {
		t.Run(point, func(t *testing.T) {
			p := diverged(t)
			wt := filepath.Join(p.Path, ".incognito")
			faultinject.Crash(t, "TestHelperCrashPull", point, "GI_HELPER_PROJECT="+p.Path)

			// Private notes are intact on disk right after the kill.
			if b, _ := os.ReadFile(filepath.Join(wt, "private.md")); string(b) != "secret note\n" {
				t.Fatalf("private note lost: %q", b)
			}
			// The kill left a pid lock behind. Its owner is dead, so the next
			// run must not wait for the stale age.
			t.Setenv("GITINCOGNITO_SYNC_LOCK_WAIT_SECS", "2")
			r := Pull(os.Getenv("GITINCOGNITO_HOME"), p, false)
			if r.Error != "" || r.Pulled != "merged" {
				t.Fatalf("next run did not recover: %+v", r)
			}
			if _, ok := readJournal(wt); ok {
				t.Fatal("journal not cleared")
			}
			if Merging(wt) {
				t.Fatal("still merging")
			}
			if b, _ := os.ReadFile(filepath.Join(wt, "private.md")); string(b) != "secret note\n" {
				t.Fatalf("private note lost after recovery: %q", b)
			}
			if b, _ := os.ReadFile(filepath.Join(wt, "note.md")); string(b) != "ONE remote\n\ntwo\n\nTHREE local\n" {
				t.Fatalf("note.md lost an edit: %q", b)
			}
			if out, _ := git.Run(wt, "status", "--porcelain"); out != "" {
				t.Fatalf("dirty tree: %s", out)
			}
		})
	}
}
