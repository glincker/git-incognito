package fsx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glincker/git-incognito/internal/faultinject"
)

const (
	crashOld = "old content\n"
	crashNew = "new content\n"
)

// TestHelperAtomicWrite is the child: it replaces GI_CRASH_FILE and takes the
// lock GI_CRASH_LOCK around the write, like a real command.
func TestHelperAtomicWrite(t *testing.T) {
	if !faultinject.InChild() {
		t.Skip("helper process only")
	}
	err := WithLock(context.Background(), os.Getenv("GI_CRASH_LOCK"), func() error {
		return WriteFileAtomic(os.Getenv("GI_CRASH_FILE"), []byte(crashNew), 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAtomicWriteSurvivesCrashAtEveryPoint(t *testing.T) {
	// The three steps are named in atomic.go. A point that is renamed or
	// removed makes Crash fail, so this list cannot drift silently.
	for _, point := range []string{"fsx.after-temp-write", "fsx.before-rename", "fsx.after-rename"} {
		t.Run(point, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "index.json")
			lock := path + ".lock"
			if err := os.WriteFile(path, []byte(crashOld), 0o600); err != nil {
				t.Fatal(err)
			}
			faultinject.Crash(t, "TestHelperAtomicWrite", point, "GI_CRASH_FILE="+path, "GI_CRASH_LOCK="+lock)

			// Never a half written file: the old bytes or the new bytes.
			b, err := os.ReadFile(path)
			if err != nil || (string(b) != crashOld && string(b) != crashNew) {
				t.Fatalf("file is neither old nor new: %q %v", b, err)
			}
			if point == "fsx.after-rename" && string(b) != crashNew {
				t.Fatalf("rename happened but file is %q", b)
			}
			if point != "fsx.after-rename" && string(b) != crashOld {
				t.Fatalf("crash before rename changed the file: %q", b)
			}
			// The killed process left a lock file, but the kernel lock died with it.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			l, err := Acquire(ctx, lock)
			if err != nil {
				t.Fatalf("stale lock blocks the next run: %v", err)
			}
			l.Unlock()
			// The next run recovers and replaces the file.
			faultinject.Run(t, "TestHelperAtomicWrite", "GI_CRASH_FILE="+path, "GI_CRASH_LOCK="+lock)
			if b, _ := os.ReadFile(path); string(b) != crashNew {
				t.Fatalf("next write did not land: %q", b)
			}
			// Only leftover temp files may remain, never a second copy of the data under the real name.
			ents, _ := os.ReadDir(dir)
			for _, e := range ents {
				n := e.Name()
				if n != "index.json" && n != "index.json.lock" && !strings.HasPrefix(n, ".index.json.tmp-") {
					t.Fatalf("unexpected file %q", n)
				}
			}
		})
	}
}
