package git_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/testutil"
)

func needSh(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell for git aliases")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
}

func TestRunIgnoresInheritedHookEnv(t *testing.T) {
	testutil.Setup(t)
	target := testutil.Project(t, "target")
	decoy := testutil.Project(t, "decoy")
	t.Setenv("GIT_DIR", decoy+"/.git")
	t.Setenv("GIT_WORK_TREE", decoy)
	t.Setenv("GIT_INDEX_FILE", decoy+"/.git/index")
	got, err := git.RunIsolated(target, "rev-parse", "--show-toplevel")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := git.Run(target, "rev-parse", "--show-toplevel")
	if got != want || strings.Contains(got, "decoy") {
		t.Fatalf("ran against the decoy: %q", got)
	}
}

func TestChildEnvironment(t *testing.T) {
	needSh(t)
	testutil.Setup(t)
	dir := testutil.Project(t, "p")
	t.Setenv("GIT_INDEX_FILE", "/nonexistent/index")
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	out, err := git.Run(dir, "-c", "alias.e=!env", "e")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"GIT_INDEX_FILE=", "LC_ALL=de_DE.UTF-8"} {
		if strings.Contains(out, bad) {
			t.Fatalf("child env leaked %s", bad)
		}
	}
	for _, want := range []string{"LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0"} {
		if !strings.Contains(out, want) {
			t.Fatalf("child env missing %s", want)
		}
	}
}

func TestStderrStaysOutOfOutput(t *testing.T) {
	needSh(t)
	testutil.Setup(t)
	dir := testutil.Project(t, "p")
	out, err := git.Run(dir, "-c", "alias.w=!echo warning >&2; echo data", "w")
	if err != nil || out != "data" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	so, se, err := git.Output(context.Background(), dir, "-c", "alias.w=!echo warning >&2; echo data", "w")
	if err != nil || strings.Contains(so, "warning") || !strings.Contains(se, "warning") {
		t.Fatalf("stdout=%q stderr=%q err=%v", so, se, err)
	}
	_, err = git.Run(dir, "-c", "alias.f=!echo oops >&2; exit 3", "f")
	var ge *git.Error
	if !errors.As(err, &ge) || ge.Out != "oops" {
		t.Fatalf("want stderr in Error.Out, got %v", err)
	}
}

func TestQuotepathOff(t *testing.T) {
	testutil.Setup(t)
	dir := testutil.Project(t, "p")
	name := "caf\u00e9.md"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := git.Run(dir, "ls-files", "--others")
	if err != nil || !strings.Contains(out, name) {
		t.Fatalf("path was quoted: %q err=%v", out, err)
	}
}

func TestTimeoutKillsChild(t *testing.T) {
	needSh(t)
	testutil.Setup(t)
	dir := testutil.Project(t, "p")
	t.Setenv("GITINCOGNITO_GIT_TIMEOUT_SECS", "1")
	start := time.Now()
	_, err := git.Run(dir, "-c", "alias.s=!sleep 30", "s")
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline error, got %v", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("child not killed, took %s", d)
	}
}

func TestContextCancel(t *testing.T) {
	needSh(t)
	testutil.Setup(t)
	dir := testutil.Project(t, "p")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := git.RunContext(ctx, dir, "-c", "alias.s=!sleep 30", "s")
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 10*time.Second {
		t.Fatalf("err=%v after %s", err, time.Since(start))
	}
}

func TestStreamLargeOutputBoundedMemory(t *testing.T) {
	needSh(t)
	testutil.Setup(t)
	dir := testutil.Project(t, "p")
	const total = 50 << 20
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	s, err := git.Start(context.Background(), dir, "-c", "alias.big=!yes 0123456789abcdef | head -c 52428800", "big")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var bytes, lines int
	if err := s.Lines(func(l []byte) error { bytes += len(l) + 1; lines++; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := s.Wait(); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if bytes < total-32 || lines == 0 {
		t.Fatalf("read %d bytes in %d lines", bytes, lines)
	}
	// Cumulative allocation, not just live heap: holding or copying 50 MB would blow this.
	if grown := after.TotalAlloc - before.TotalAlloc; grown > 16<<20 {
		t.Fatalf("allocated %d MB for a 50 MB stream", grown>>20)
	}
}

func TestStreamNULRecords(t *testing.T) {
	testutil.Setup(t)
	dir := testutil.Project(t, "p")
	testutil.Git(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x")
	s, err := git.Start(context.Background(), dir, "log", "-n1", "-z", "--format=%s")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var got []string
	if err := s.Records(0, func(r []byte) error { got = append(got, string(r)); return nil }); err != nil {
		t.Fatal(err)
	}
	if err := s.Wait(); err != nil || len(got) != 1 || got[0] != "x" {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestStreamCloseStopsEarly(t *testing.T) {
	needSh(t)
	testutil.Setup(t)
	dir := testutil.Project(t, "p")
	s, err := git.Start(context.Background(), dir, "-c", "alias.big=!yes", "big")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	stop := errors.New("stop")
	_ = s.Lines(func([]byte) error {
		n++
		if n == 10 {
			return stop
		}
		return nil
	})
	start := time.Now()
	if err := s.Close(); err != nil || time.Since(start) > 10*time.Second {
		t.Fatalf("close err=%v after %s", err, time.Since(start))
	}
}

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in      string
		want    git.Version
		wantErr bool
	}{
		{"git version 2.49.0", git.Version{2, 49, 0}, false},
		{"git version 2.39.5 (Apple Git-154)", git.Version{2, 39, 5}, false},
		{"git version 2.42", git.Version{2, 42, 0}, false},
		{"git version 2.45.1.windows.1", git.Version{2, 45, 1}, false},
		{"nonsense", git.Version{}, true},
	}
	for _, c := range cases {
		got, err := git.ParseVersion(c.in)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("%q: got %v err %v", c.in, got, err)
		}
	}
}

func TestCapabilities(t *testing.T) {
	old, _ := git.ParseVersion("git version 2.41.0")
	cur, _ := git.ParseVersion("git version 2.42.0")
	if old.Has(git.CapOrphanWorktree) || !old.Has(git.CapLsFilesFormat) {
		t.Fatal("2.41 capabilities wrong")
	}
	if !cur.Has(git.CapOrphanWorktree) || cur.Has(git.Capability("nope")) {
		t.Fatal("2.42 capabilities wrong")
	}
	if !cur.AtLeast(2, 42) || old.AtLeast(2, 42) {
		t.Fatal("AtLeast wrong")
	}
	if _, err := git.Probe(context.Background()); err != nil {
		t.Fatal(err)
	}
}
