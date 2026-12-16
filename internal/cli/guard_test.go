package cli_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/testutil"
)

func prose(seed string, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%s step %d: rotate the credentials for service-%d once the audit window closes on day %d\n", seed, i, i*7%13, i*3)
	}
	return b.String()
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, root, msg string, extra ...string) {
	t.Helper()
	args := append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", msg}, extra...)
	testutil.Git(t, root, args...)
}

// guarded returns a linked project whose notes hold one private plan.
func guarded(t *testing.T) (proj, note string) {
	t.Helper()
	_, _, proj = linked(t)
	note = prose("alpha", 80)
	write(t, proj, ".incognito/plan.md", note)
	return
}

func TestGuardCheckStaged(t *testing.T) {
	edited := strings.Replace(prose("alpha", 80), "alpha step 20:", "alpha step twenty, edited:", 1)
	cases := []struct {
		name  string
		setup func(t *testing.T, proj string)
		env   map[string]string
		want  int
		kind  string
	}{
		{"notes path forced into the index", func(t *testing.T, p string) {
			write(t, p, "pkg/.incognito/plan.md", "copied\n")
			testutil.Git(t, p, "add", "-f", "pkg/.incognito/plan.md")
		}, nil, 2, guard.KindNotesPath},
		{"user block glob", func(t *testing.T, p string) {
			if code, out := run(t, p, "guard", "block", "add", "plans/**"); code != 0 {
				t.Fatal(out)
			}
			write(t, p, "plans/q3.md", "hello\n")
			testutil.Git(t, p, "add", "plans/q3.md")
		}, nil, 2, guard.KindBlockedPath},
		{"renamed and lightly edited note", func(t *testing.T, p string) {
			write(t, p, "docs/guide.md", edited)
			testutil.Git(t, p, "add", "docs/guide.md")
		}, nil, 2, guard.KindFingerprint},
		{"unrelated file passes", func(t *testing.T, p string) {
			write(t, p, "docs/public.md", prose("public", 80))
			testutil.Git(t, p, "add", "docs/public.md")
		}, nil, 0, ""},
		{"thresholds from env change the result", func(t *testing.T, p string) {
			write(t, p, "docs/guide.md", edited)
			testutil.Git(t, p, "add", "docs/guide.md")
		}, map[string]string{guard.EnvMinMatches: "1000", guard.EnvMinPercent: "101"}, 0, ""},
		{"block word is case insensitive", func(t *testing.T, p string) {
			if code, out := run(t, p, "guard", "words", "add", "Project-Falcon"); code != 0 {
				t.Fatal(out)
			}
			write(t, p, "src/a.txt", "see the PROJECT-falcon rollout\n")
			testutil.Git(t, p, "add", "src/a.txt")
		}, nil, 2, guard.KindWord},
		{"CLAUDE.md is not blocked by default", func(t *testing.T, p string) {
			write(t, p, "CLAUDE.md", "build with make\n")
			testutil.Git(t, p, "add", "CLAUDE.md")
		}, nil, 0, ""},
		{"CLAUDE.md blocked when listed", func(t *testing.T, p string) {
			if code, out := run(t, p, "guard", "block", "add", "CLAUDE.md"); code != 0 {
				t.Fatal(out)
			}
			write(t, p, "CLAUDE.md", "build with make\n")
			testutil.Git(t, p, "add", "CLAUDE.md")
		}, nil, 2, guard.KindBlockedPath},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			proj, _ := guarded(t)
			tc.setup(t, proj)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			code, out := run(t, proj, "guard", "check", "--staged", "--json")
			if code != tc.want {
				t.Fatalf("exit %d want %d: %s", code, tc.want, out)
			}
			if tc.kind != "" && !strings.Contains(out, `"kind":"`+tc.kind+`"`) {
				t.Fatalf("want kind %s: %s", tc.kind, out)
			}
		})
	}
}

func TestGuardRangeCatchesMessageAndAddedFile(t *testing.T) {
	proj, note := guarded(t)
	base := testutil.Git(t, proj, "rev-parse", "HEAD")
	write(t, proj, "docs/ok.md", prose("public", 20))
	testutil.Git(t, proj, "add", "docs/ok.md")
	commit(t, proj, "docs: add guide")
	if code, out := run(t, proj, "guard", "check", "--range", base+"..HEAD"); code != 0 {
		t.Fatalf("clean range: %d %s", code, out)
	}
	write(t, proj, "docs/more.md", "x\n")
	testutil.Git(t, proj, "add", "docs/more.md")
	commit(t, proj, "docs: notes\n\n"+note[:1500])
	code, out := run(t, proj, "guard", "check", "--range", base+"..HEAD", "--json")
	if code != 2 || !strings.Contains(out, "commit message") {
		t.Fatalf("message leak: %d %s", code, out)
	}
	if code, _ := run(t, proj, "guard", "check", "--staged"); code != 0 {
		t.Fatal("staged mode must stay clean, the leak is only in history")
	}
}

func TestGuardRangeBlockWordInMessage(t *testing.T) {
	proj, _ := guarded(t)
	base := testutil.Git(t, proj, "rev-parse", "HEAD")
	run(t, proj, "guard", "words", "add", "codename-x")
	commit(t, proj, "fix: finish CodeName-X work", "--allow-empty")
	if code, out := run(t, proj, "guard", "check", "--range", base+"..HEAD"); code != 2 || !strings.Contains(out, "commit message") {
		t.Fatalf("%d %s", code, out)
	}
}

func TestGuardJSONSchema(t *testing.T) {
	proj, _ := guarded(t)
	_, out := run(t, proj, "guard", "check", "--json")
	var clean struct {
		Schema   int               `json:"schema"`
		OK       bool              `json:"ok"`
		Mode     string            `json:"mode"`
		Findings []json.RawMessage `json:"findings"`
	}
	if err := json.Unmarshal([]byte(out), &clean); err != nil || clean.Schema != 1 || !clean.OK || clean.Findings == nil || len(clean.Findings) != 0 {
		t.Fatalf("clean report: %v %+v %s", err, clean, out)
	}
	write(t, proj, "pkg/.incognito/plan.md", "copied\n")
	testutil.Git(t, proj, "add", "-f", "pkg/.incognito/plan.md")
	code, out := run(t, proj, "guard", "check", "--json")
	var bad struct {
		Schema   int  `json:"schema"`
		OK       bool `json:"ok"`
		Findings []struct {
			Kind   string `json:"kind"`
			Path   string `json:"path"`
			Detail string `json:"detail"`
		} `json:"findings"`
	}
	if err := json.Unmarshal([]byte(out), &bad); err != nil || code != 2 || bad.OK || len(bad.Findings) == 0 ||
		bad.Findings[0].Kind == "" || bad.Findings[0].Path == "" || bad.Findings[0].Detail == "" {
		t.Fatalf("leak report: %v %d %s", err, code, out)
	}
}

func TestGuardCheckRejectsBadFlags(t *testing.T) {
	proj, _ := guarded(t)
	for _, args := range [][]string{{"--staged", "--range", "a..b"}, {"--range", "nodots"}, {"--range", "--x..HEAD"}} {
		if code, _ := run(t, proj, append([]string{"guard", "check"}, args...)...); code != 1 {
			t.Fatalf("%v: want exit 1, got %d", args, code)
		}
	}
}

const legacyPreCommit = `#!/bin/sh
echo user-hook-line
# gitincognitor-guard
if git diff --cached --name-only | grep -q '^\.incognito/'; then
  echo 'git-incognito: refusing to commit files under .incognito/' >&2
  exit 1
fi
`

func TestGuardInstallUpgradesLegacyHookIdempotently(t *testing.T) {
	proj, _ := guarded(t)
	hook := filepath.Join(proj, ".git", "hooks", "pre-commit")
	write(t, proj, ".git/hooks/pre-commit", legacyPreCommit)
	var first string
	for i := 0; i < 3; i++ {
		if code, out := run(t, proj, "guard", "install"); code != 0 {
			t.Fatal(out)
		}
		b, _ := os.ReadFile(hook)
		if i == 0 {
			first = string(b)
		} else if string(b) != first {
			t.Fatalf("install is not idempotent:\n%s\n---\n%s", first, b)
		}
	}
	if strings.Count(first, "git-incognito-guard:start") != 1 || strings.Contains(first, "gitincognitor-guard") ||
		!strings.Contains(first, "echo user-hook-line") || !strings.HasPrefix(first, "#!/bin/sh\n") {
		t.Fatalf("bad upgrade:\n%s", first)
	}
	pp, _ := os.ReadFile(filepath.Join(proj, ".git", "hooks", "pre-push"))
	if !strings.Contains(string(pp), "guard check --range") {
		t.Fatalf("pre-push:\n%s", pp)
	}
}

func runHook(t *testing.T, proj, hook string, env ...string) (int, string) {
	t.Helper()
	cmd := exec.Command("/bin/sh", filepath.Join(proj, ".git", "hooks", hook))
	cmd.Dir = proj
	cmd.Env = append([]string{"PATH=" + t.TempDir(), "HOME=" + t.TempDir()}, env...)
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return code, string(out)
}

func TestGuardHookFailsClosedWhenBinaryMissing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook is run with /bin/sh, which the Windows runner does not have on its path")
	}
	proj, _ := guarded(t)
	if code, out := run(t, proj, "guard", "install", "--bin", filepath.Join(t.TempDir(), "gone")); code != 0 {
		t.Fatal(out)
	}
	for _, hook := range []string{"pre-commit", "pre-push"} {
		code, out := runHook(t, proj, hook)
		if code != 1 || !strings.Contains(out, "binary not found") {
			t.Fatalf("%s must fail closed: %d %s", hook, code, out)
		}
		code, out = runHook(t, proj, hook, guard.EnvAllowMissing+"=1")
		if code != 0 || !strings.Contains(out, "binary not found") {
			t.Fatalf("%s opt-in must warn and pass: %d %s", hook, code, out)
		}
		code, out = runHook(t, proj, hook, "GITINCOGNITOR_GUARD_ALLOW_MISSING=1")
		if code != 0 {
			t.Fatalf("%s legacy opt-in must pass: %d %s", hook, code, out)
		}
	}
}

func TestGuardHooksBlockCommitAndPushEndToEnd(t *testing.T) {
	proj, note := guarded(t)
	bare := testutil.BareRemote(t)
	testutil.Git(t, proj, "remote", "add", "public", bare)
	if code, out := run(t, proj, "guard", "install", "--bin", testutil.Binary(t)); code != 0 {
		t.Fatal(out)
	}
	write(t, proj, "docs/copy.md", note)
	testutil.Git(t, proj, "add", "docs/copy.md")
	if _, err := exec.Command("git", "-C", proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "docs: copy").CombinedOutput(); err == nil {
		t.Fatal("pre-commit must block the copied note")
	}
	commit(t, proj, "docs: copy", "--no-verify")
	out, err := exec.Command("git", "-C", proj, "push", "public", "main").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "guard:") {
		t.Fatalf("pre-push must block: %v %s", err, out)
	}
	if got := testutil.Git(t, bare, "branch", "--list"); got != "" {
		t.Fatalf("nothing may reach the remote: %q", got)
	}
	testutil.Git(t, proj, "reset", "-q", "--hard", "HEAD~1")
	if out, err := exec.Command("git", "-C", proj, "push", "public", "main").CombinedOutput(); err != nil {
		t.Fatalf("clean history must push: %v %s", err, out)
	}
}

func TestSyncRefreshesIndexAndDoctorReportsGuard(t *testing.T) {
	home, _, proj := linked(t)
	write(t, proj, ".incognito/plan.md", prose("alpha", 40))
	if code, out := run(t, proj, "doctor", "--json"); !strings.Contains(out, `"name":"guard-index","level":"warn"`) || !strings.Contains(out, `"name":"guard-hooks","level":"warn"`) {
		t.Fatalf("expected warnings before setup: %d %s", code, out)
	}
	if code, out := run(t, proj, "sync", "--force"); code != 0 {
		t.Fatal(out)
	}
	idx := filepath.Join(home, "guard", "demo.json")
	st1, err := os.Stat(idx)
	if err != nil {
		t.Fatalf("sync must build the index: %v", err)
	}
	if code, out := run(t, proj, "sync", "--force"); code != 0 {
		t.Fatal(out)
	}
	if st2, _ := os.Stat(idx); !st2.ModTime().Equal(st1.ModTime()) {
		t.Fatal("unchanged notes must not rewrite the index")
	}
	if code, out := run(t, proj, "guard", "install"); code != 0 {
		t.Fatal(out)
	}
	_, out := run(t, proj, "doctor", "--json")
	if !strings.Contains(out, `"name":"guard-index","level":"ok"`) || !strings.Contains(out, `"name":"guard-hooks","level":"ok"`) {
		t.Fatalf("expected ok guard checks: %s", out)
	}
	write(t, proj, ".incognito/plan.md", prose("beta", 40))
	if _, out := run(t, proj, "doctor", "--json"); !strings.Contains(out, `"name":"guard-index","level":"warn"`) {
		t.Fatalf("changed notes make the index stale: %s", out)
	}
}

func TestLinkGuardFlagInstallsUpgradeableHooks(t *testing.T) {
	testutil.Setup(t)
	remote := testutil.BareRemote(t)
	proj := testutil.Project(t, "demo")
	if code, out := run(t, proj, "init", "--remote", remote); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, proj, "link", "--guard"); code != 0 {
		t.Fatal(out)
	}
	b, _ := os.ReadFile(filepath.Join(proj, ".git", "hooks", "pre-push"))
	if !strings.Contains(string(b), "git-incognito-guard:start") {
		t.Fatalf("link --guard must install the new hooks:\n%s", b)
	}
}

func TestGuardIndexReportsShortNotes(t *testing.T) {
	_, _, proj := linked(t)
	write(t, proj, ".incognito/long.md", prose("alpha", 80))
	tiny := "private tiny secret plan"
	write(t, proj, ".incognito/tiny.md", tiny)
	code, out := run(t, proj, "guard", "index", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	var r struct {
		Notes   int      `json:"notes"`
		Skipped []string `json:"skipped"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if len(r.Skipped) != 1 || r.Skipped[0] != "tiny.md" || r.Notes < 2 {
		t.Fatalf("want only tiny.md skipped, got %+v", r)
	}
	if _, h := run(t, proj, "guard", "index"); !strings.Contains(h, "tiny.md") || !strings.Contains(h, guard.EnvSkipBelow) || strings.Contains(h, "long.md") || strings.Contains(h, tiny) {
		t.Fatalf("human output wrong: %s", h)
	}
	if _, d := run(t, proj, "doctor", "--json"); !strings.Contains(d, `"name":"guard-coverage","level":"warn"`) || strings.Contains(d, tiny) {
		t.Fatalf("doctor: %s", d)
	}
}

func TestGuardIndexNormalNoteNotReported(t *testing.T) {
	proj, _ := guarded(t)
	_, out := run(t, proj, "guard", "index", "--json")
	if !strings.Contains(out, `"skipped":[]`) {
		t.Fatalf("expected empty skipped: %s", out)
	}
	if _, d := run(t, proj, "doctor", "--json"); !strings.Contains(d, `"name":"guard-coverage","level":"ok"`) {
		t.Fatalf("doctor: %s", d)
	}
}
