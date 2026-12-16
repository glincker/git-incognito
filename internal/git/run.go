package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// scrubbed lists variables git sets for hooks that would redirect a child git
// to the wrong repository, index or config. Everything else is inherited.
var scrubbed = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_PREFIX", "GIT_COMMON_DIR",
	"GIT_NAMESPACE", "GIT_QUARANTINE_PATH", "GIT_CONFIG_PARAMETERS",
	"GIT_PAGER", "PAGER", "GIT_EXTERNAL_DIFF", "GIT_EDITOR", "GIT_SEQUENCE_EDITOR",
}

const (
	// stderrCap bounds the stderr kept for error messages.
	stderrCap = 64 << 10
	// killGrace is how long Wait lingers on pipes after a kill.
	killGrace = 2 * time.Second
	// defaultTimeoutSecs applies when GITINCOGNITO_GIT_TIMEOUT_SECS is unset.
	defaultTimeoutSecs = 120
)

// Env returns a clean environment for a child git process.
func Env() []string { return scrubEnv(os.Environ()) }

func scrubEnv(in []string) []string {
	drop := make(map[string]bool, len(scrubbed))
	for _, k := range scrubbed {
		drop[k] = true
	}
	out := make([]string, 0, len(in)+5)
	for _, kv := range in {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] || k == "LC_ALL" || k == "GIT_TERMINAL_PROMPT" || k == "GIT_OPTIONAL_LOCKS" {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_PAGER=cat", "PAGER=cat")
}

// globalArgs go before the caller's arguments, so a caller's own -c wins.
func globalArgs(args []string) []string {
	return append([]string{"--no-pager", "-c", "core.quotepath=false"}, args...)
}

// Timeout is the per-call limit used by Run. GITINCOGNITO_GIT_TIMEOUT_SECS
// overrides it, and 0 disables the limit.
func Timeout() time.Duration {
	n := defaultTimeoutSecs
	if v := os.Getenv("GITINCOGNITO_GIT_TIMEOUT_SECS"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p >= 0 {
			n = p
		}
	}
	return time.Duration(n) * time.Second
}

func command(ctx context.Context, dir string, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", globalArgs(args)...)
	cmd.Dir = dir
	cmd.Env = Env()
	cmd.WaitDelay = killGrace
	return cmd
}

// capBuffer keeps the first stderrCap bytes and drops the rest.
type capBuffer struct{ b bytes.Buffer }

func (c *capBuffer) Write(p []byte) (int, error) {
	if room := stderrCap - c.b.Len(); room > 0 {
		c.b.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// Output runs git in dir and returns stdout and stderr separately, untrimmed.
// Cancelling ctx kills the child.
func Output(ctx context.Context, dir string, args ...string) (stdout, stderr string, err error) {
	cmd := command(ctx, dir, args)
	var out bytes.Buffer
	var errb capBuffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	stdout, stderr = out.String(), errb.b.String()
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			err = cerr
		}
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = strings.TrimSpace(stdout)
		}
		err = &Error{Args: args, Out: msg, Err: err}
	}
	return stdout, stderr, err
}

// RunContext is Run with a caller supplied context. The default timeout still applies.
func RunContext(ctx context.Context, dir string, args ...string) (string, error) {
	if d := Timeout(); d > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d)
		defer cancel()
	}
	out, _, err := Output(ctx, dir, args...)
	if err != nil {
		// Callers match failure text in the first result, so it carries the
		// error message here. Successful output never includes stderr.
		var ge *Error
		if errors.As(err, &ge) {
			return ge.Out, err
		}
	}
	return strings.TrimSpace(out), err
}

// Run executes git in dir (may be empty) and returns trimmed stdout only.
// On success stderr is never part of the result. On failure the result is the
// error text (stderr, or stdout when stderr is empty), also in Error.Out.
func Run(dir string, args ...string) (string, error) {
	return RunContext(context.Background(), dir, args...)
}

// RunIsolated is Run under its explicit name for notes and store calls. Every
// call already runs with an inherited repo environment removed.
func RunIsolated(dir string, args ...string) (string, error) { return Run(dir, args...) }
