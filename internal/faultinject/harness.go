package faultinject

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// EnvChild is set to 1 in a process started by Crash or Run.
const EnvChild = "GITINCOGNITO_CRASH_CHILD"

// InChild reports whether this test process was started by Crash or Run.
// A helper test calls t.Skip when it is false, so a plain `go test` skips it.
func InChild() bool { return os.Getenv(EnvChild) == "1" }

func child(helper, point string, env []string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^"+helper+"$")
	cmd.Env = append(os.Environ(), EnvChild+"=1", EnvPoint+"="+point, EnvLegacy+"=")
	cmd.Env = append(cmd.Env, env...)
	return cmd
}

// Crash re-runs the test binary with only the helper test selected and the
// crash point armed. It fails the test unless the child dies at that point
// (exit 137). A child that exits 0 means the point was never reached, which
// is a bug in the test or the point name, so that fails too.
func Crash(t testing.TB, helper, point string, env ...string) {
	t.Helper()
	out, err := child(helper, point, env).CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != ExitCode {
		t.Fatalf("child did not die at %q (err=%v)\n%s", point, err, tail(out))
	}
}

// Run runs the helper with no crash point armed and fails unless it exits 0.
func Run(t testing.TB, helper string, env ...string) {
	t.Helper()
	if out, err := child(helper, "", env).CombinedOutput(); err != nil {
		t.Fatalf("helper %s failed: %v\n%s", helper, err, tail(out))
	}
}

func tail(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 2000 {
		s = s[len(s)-2000:]
	}
	return s
}
