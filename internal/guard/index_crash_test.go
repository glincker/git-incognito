package guard_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/glincker/git-incognito/internal/faultinject"
	"github.com/glincker/git-incognito/internal/fsx"
	"github.com/glincker/git-incognito/internal/guard"
)

// TestHelperIndexRebuild is the child: one forced rebuild of the index.
func TestHelperIndexRebuild(t *testing.T) {
	if !faultinject.InChild() {
		t.Skip("helper process only")
	}
	if _, _, err := guard.Rebuild(os.Getenv("GI_CRASH_INDEX"), os.Getenv("GI_CRASH_NOTES"), true, false); err != nil {
		t.Fatal(err)
	}
}

func TestIndexRebuildSurvivesCrashAtEveryPoint(t *testing.T) {
	points := []string{
		"guard.rebuild.before-save", "guard.rebuild.after-save",
		"fsx.after-temp-write", "fsx.before-rename", "fsx.after-rename",
	}
	for _, point := range points {
		t.Run(point, func(t *testing.T) {
			root := t.TempDir()
			notes := filepath.Join(root, "notes")
			idx := filepath.Join(root, "home", "guard", "p.json")
			if err := os.MkdirAll(notes, 0o700); err != nil {
				t.Fatal(err)
			}
			body := prose("crash", 60)
			if err := os.WriteFile(filepath.Join(notes, "private.md"), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			// A first good index, so a half written replacement would show.
			if _, _, err := guard.Rebuild(idx, notes, true, false); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(notes, "second.md"), []byte(prose("more", 60)), 0o600); err != nil {
				t.Fatal(err)
			}
			env := []string{"GI_CRASH_INDEX=" + idx, "GI_CRASH_NOTES=" + notes}
			// The key is already on disk, so the only fsx write in the child is the index.
			faultinject.Crash(t, "TestHelperIndexRebuild", point, env...)

			// Private notes are untouched.
			if b, _ := os.ReadFile(filepath.Join(notes, "private.md")); string(b) != body {
				t.Fatal("private note changed")
			}
			// The index on disk parses: old or new, never half written.
			ix, err := guard.LoadIndex(idx)
			if err != nil || ix == nil {
				t.Fatalf("index unreadable after crash: %v", err)
			}
			// No stray lock blocks the next run.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			l, err := fsx.Acquire(ctx, idx+".lock")
			if err != nil {
				t.Fatalf("lock blocks next run: %v", err)
			}
			l.Unlock()
			// The next run recovers and the index matches the notes again.
			ix, _, err = guard.Refresh(idx, notes)
			if err != nil {
				t.Fatal(err)
			}
			if ix.Digest != guard.NotesDigest(notes, guard.ParamsFromEnv()) {
				t.Fatal("index does not match the notes after recovery")
			}
		})
	}
}
