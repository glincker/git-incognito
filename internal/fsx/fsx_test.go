package fsx

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMain doubles as the child process for the cross-process tests.
func TestMain(m *testing.M) {
	switch os.Getenv("FSX_HELPER") {
	case "write":
		helperWrite()
	case "hold":
		helperHold()
	case "crash":
		helperCrash()
	}
	os.Exit(m.Run())
}

func helperWrite() {
	path := os.Getenv("FSX_PATH")
	id := os.Getenv("FSX_ID")
	for i := 0; i < 30; i++ {
		body := strings.Repeat(fmt.Sprintf("%s-%d\n", id, i), 200)
		if err := WriteFileAtomic(path, []byte(body), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	os.Exit(0)
}

func helperHold() {
	l, err := Acquire(context.Background(), os.Getenv("FSX_PATH"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	_ = l
	fmt.Println("locked")
	time.Sleep(time.Minute)
	os.Exit(0)
}

func helperCrash() {
	failpoint = func(step string) error {
		if step == os.Getenv("FSX_STEP") {
			os.Exit(137)
		}
		return nil
	}
	_ = WriteFileAtomic(os.Getenv("FSX_PATH"), []byte("new contents"), 0o644)
	os.Exit(0)
}

func child(t *testing.T, mode string, env ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=NONE")
	cmd.Env = append(os.Environ(), append([]string{"FSX_HELPER=" + mode}, env...)...)
	return cmd
}

func noTemps(t *testing.T, dir string) {
	t.Helper()
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("leftover temp file %s", e.Name())
		}
	}
}

func TestWriteFileAtomicBasics(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if err := WriteFileAtomic(p, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(p, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if string(b) != "two" {
		t.Fatalf("got %q", b)
	}
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(p)
		if st.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", st.Mode())
		}
	}
	noTemps(t, dir)
}

func TestWriteFileAtomicReplacesSymlinkNotTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on windows")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	os.WriteFile(target, []byte("keep"), 0o644)
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(link, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(target); string(b) != "keep" {
		t.Fatalf("target was written through the link: %q", b)
	}
}

func TestCrashLeavesOldFileIntact(t *testing.T) {
	for _, step := range []string{"after-temp-write", "before-rename"} {
		t.Run(step, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, "state")
			os.WriteFile(p, []byte("old contents"), 0o644)
			failpoint = func(s string) error {
				if s == step {
					return errors.New("injected")
				}
				return nil
			}
			defer func() { failpoint = nil }()
			if err := WriteFileAtomic(p, []byte("new contents"), 0o644); err == nil {
				t.Fatal("want error")
			}
			if b, _ := os.ReadFile(p); string(b) != "old contents" {
				t.Fatalf("old file damaged: %q", b)
			}
			noTemps(t, dir)
		})
	}
}

func TestKilledProcessLeavesOldFileIntact(t *testing.T) {
	for _, step := range []string{"after-temp-write", "before-rename"} {
		dir := t.TempDir()
		p := filepath.Join(dir, "state")
		os.WriteFile(p, []byte("old contents"), 0o644)
		err := child(t, "crash", "FSX_PATH="+p, "FSX_STEP="+step).Run()
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("%s: child should have been killed, got %v", step, err)
		}
		if b, _ := os.ReadFile(p); string(b) != "old contents" {
			t.Fatalf("%s: old file damaged: %q", step, b)
		}
	}
	// After a real kill the temp file may remain; the next write must still work.
	dir := t.TempDir()
	p := filepath.Join(dir, "state")
	if err := WriteFileAtomic(p, []byte("fine"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentGoroutineWriters(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "shared")
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				body := strings.Repeat(fmt.Sprintf("g%d-%d\n", g, i), 300)
				if err := WriteFileAtomic(p, []byte(body), 0o644); err != nil {
					t.Error(err)
					return
				}
			}
		}(g)
	}
	wg.Wait()
	assertWhole(t, p)
	noTemps(t, dir)
}

// assertWhole checks the file is one writer's complete output, never a mix.
func assertWhole(t *testing.T, p string) {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 200 && len(lines) != 300 {
		t.Fatalf("torn file: %d lines", len(lines))
	}
	for _, l := range lines {
		if l != lines[0] {
			t.Fatalf("mixed contents: %q vs %q", l, lines[0])
		}
	}
}

func TestConcurrentProcessWriters(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "shared")
	var cmds []*exec.Cmd
	for i := 0; i < 4; i++ {
		c := child(t, "write", "FSX_PATH="+p, fmt.Sprintf("FSX_ID=p%d", i))
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		cmds = append(cmds, c)
	}
	for _, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	assertWhole(t, p)
	noTemps(t, dir)
}

func TestWriteFileExcl(t *testing.T) {
	p := filepath.Join(t.TempDir(), "key")
	if err := WriteFileExcl(p, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileExcl(p, []byte("b"), 0o600); !IsExist(err) {
		t.Fatalf("want exists, got %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "a" {
		t.Fatalf("got %q", b)
	}
}

func TestLockExcludesGoroutinesAndTimesOut(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.lock")
	l, err := Acquire(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = Acquire(ctx, p)
	var le *LockedError
	if !errors.As(err, &le) {
		t.Fatalf("want LockedError, got %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) < 100*time.Millisecond {
		t.Fatalf("returned too early or wrong error: %v", err)
	}
	if le.OwnerPID != os.Getpid() || !le.Alive {
		t.Fatalf("owner info wrong: %+v", le)
	}
	l.Unlock()
	l.Unlock()
	l2, err := Acquire(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	l2.Unlock()
}

func TestLockContextCancel(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.lock")
	l, _ := Acquire(context.Background(), p)
	defer l.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	if _, err := Acquire(ctx, p); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestLockSecondProcessWaitsThenAcquiresAfterKill(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.lock")
	holder := child(t, "hold", "FSX_PATH="+p)
	out, _ := holder.StdoutPipe()
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	if strings.TrimSpace(line) != "locked" {
		t.Fatalf("holder did not lock: %q", line)
	}
	short, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	_, err := Acquire(short, p)
	cancel()
	var le *LockedError
	if !errors.As(err, &le) || le.OwnerPID != holder.Process.Pid || !le.Alive {
		t.Fatalf("live owner must not be displaced: %v", err)
	}
	go func() { time.Sleep(200 * time.Millisecond); holder.Process.Kill() }()
	ctx, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	l, err := Acquire(ctx, p)
	if err != nil {
		t.Fatalf("lock not released after kill: %v", err)
	}
	l.Unlock()
	holder.Wait()
}

func TestWithLockSerializesReadModifyWrite(t *testing.T) {
	dir := t.TempDir()
	lp, p := filepath.Join(dir, "c.lock"), filepath.Join(dir, "counter")
	os.WriteFile(p, []byte("0"), 0o644)
	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				err := WithLock(context.Background(), lp, func() error {
					b, _ := os.ReadFile(p)
					var n int
					fmt.Sscan(string(b), &n)
					return WriteFileAtomic(p, []byte(fmt.Sprint(n+1)), 0o644)
				})
				if err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if b, _ := os.ReadFile(p); string(b) != "60" {
		t.Fatalf("lost updates: %s", b)
	}
}
