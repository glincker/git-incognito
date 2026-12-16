package guard_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glincker/git-incognito/internal/fsx"
	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/testutil"
)

func tempRepo(t *testing.T) string {
	t.Helper()
	testutil.Setup(t)
	dir := t.TempDir()
	testutil.Git(t, dir, "init", "-q")
	testutil.Git(t, dir, "config", "user.name", "t")
	testutil.Git(t, dir, "config", "user.email", "t@t")
	return dir
}

func stage(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, dir, "add", name)
}

func TestParseDiffStreamMatchesParseDiff(t *testing.T) {
	diff := "diff --git a/x.txt b/x.txt\n--- a/x.txt\n+++ b/x.txt\n@@ -0,0 +1,2 @@\n+one\n++two\ndiff --git a/y b/y\n--- /dev/null\n+++ /dev/null\n@@ -1 +0,0 @@\n-gone\n"
	want := guard.ParseDiff(diff)
	got, err := guard.ParseDiffStream(strings.NewReader(diff), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("stream parse differs: %+v vs %+v", got, want)
	}
}

func TestParseDiffStreamOverLimitFails(t *testing.T) {
	_, err := guard.ParseDiffStream(strings.NewReader(strings.Repeat("+x\n", 100)), 50)
	if !errors.Is(err, guard.ErrDiffTooLarge) {
		t.Fatalf("want ErrDiffTooLarge, got %v", err)
	}
}

func TestDiffFilesReadsBinaryLookingFiles(t *testing.T) {
	dir := tempRepo(t)
	stage(t, dir, "blob.dat", "secret plan line\x00more text after a NUL byte\n")
	files, err := guard.DiffFiles(context.Background(), dir, "diff", "--cached", "-U0", "--no-color", "--no-ext-diff")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || !strings.Contains(files[0].Added, "secret plan line") {
		t.Fatalf("binary-looking file must be scanned as text: %+v", files)
	}
}

func TestDiffFilesIgnoresTextconv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("textconv driver uses sh")
	}
	dir := tempRepo(t)
	testutil.Git(t, dir, "config", "diff.hide.textconv", "echo nothing-to-see #")
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.md diff=hide\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stage(t, dir, "n.md", "the private rollout note\n")
	files, err := guard.DiffFiles(context.Background(), dir, "diff", "--cached", "-U0", "--no-color", "--no-ext-diff")
	if err != nil {
		t.Fatal(err)
	}
	var all string
	for _, f := range files {
		all += f.Added
	}
	if !strings.Contains(all, "private rollout note") || strings.Contains(all, "nothing-to-see") {
		t.Fatalf("a textconv filter must not rewrite the scanned text: %q", all)
	}
}

func TestDiffFilesFailsClosed(t *testing.T) {
	dir := tempRepo(t)
	stage(t, dir, "a.txt", "hello world\n")
	ctx := context.Background()

	if _, err := guard.DiffFiles(ctx, dir, "show", "--format=", "-U0", "deadbeefdeadbeef", "--"); err == nil {
		t.Fatal("git failure must be an error, not an empty clean result")
	}
	if _, err := guard.DiffFiles(ctx, t.TempDir(), "diff", "--cached", "-U0"); err == nil {
		t.Fatal("running outside a repository must be an error")
	}

	t.Setenv(guard.EnvDiffMaxBytes, "10")
	if _, err := guard.DiffFiles(ctx, dir, "diff", "--cached", "-U0"); !errors.Is(err, guard.ErrDiffTooLarge) {
		t.Fatalf("a diff over the limit must fail, got %v", err)
	}
	t.Setenv(guard.EnvDiffMaxBytes, "")

	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := guard.DiffFiles(cctx, dir, "diff", "--cached", "-U0"); err == nil {
		t.Fatal("a cancelled scan must be an error")
	}
}

func notesFixture(t *testing.T) (idx, notes string) {
	t.Helper()
	home := testutil.Setup(t)
	notes = filepath.Join(t.TempDir(), "notes")
	if err := os.MkdirAll(notes, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(notes, "a.md"), []byte(prose("lock", 40)), 0o600); err != nil {
		t.Fatal(err)
	}
	return guard.IndexPath(home, "p"), notes
}

func TestRefreshWaitsForIndexLock(t *testing.T) {
	idx, notes := notesFixture(t)
	if err := os.MkdirAll(filepath.Dir(idx), 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := fsx.Acquire(context.Background(), idx+".lock")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, _, err := guard.Refresh(idx, notes); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("refresh must wait for the lock, returned %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	_ = l.Unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("refresh did not continue after the lock was released")
	}
}

func TestConcurrentRefreshBuildsOnce(t *testing.T) {
	idx, notes := notesFixture(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	built := 0
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, rebuilt, err := guard.Refresh(idx, notes)
			if err != nil {
				t.Error(err)
			}
			if rebuilt {
				mu.Lock()
				built++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if built != 1 {
		t.Fatalf("exactly one caller should build the index, %d did", built)
	}
}
