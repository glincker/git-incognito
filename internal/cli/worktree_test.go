package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/testutil"
)

var treeSeq int

// secondTree adds a linked worktree to a linked project.
func secondTree(t *testing.T, proj string) string {
	t.Helper()
	treeSeq++
	name := fmt.Sprintf("feature%d", treeSeq)
	wt := filepath.Join(t.TempDir(), name)
	testutil.Git(t, proj, "worktree", "add", "-q", "-b", name, wt)
	wt, _ = filepath.EvalSymlinks(wt)
	return wt
}

func linkedWithTree(t *testing.T) (home, proj, wt string) {
	home, _, proj = linked(t)
	wt = secondTree(t, proj)
	if code, out := run(t, wt, "worktree", "link"); code != 0 {
		t.Fatal(out)
	}
	return
}

func TestWorktreeLinkSharesOneNotesCheckout(t *testing.T) {
	_, proj, wt := linkedWithTree(t)
	fi, err := os.Lstat(filepath.Join(wt, ".incognito"))
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("want a symlink, got %v %v", fi, err)
	}
	writeNote(t, proj, "a.md", "shared")
	if b, _ := os.ReadFile(filepath.Join(wt, ".incognito", "a.md")); string(b) != "shared" {
		t.Fatalf("note not visible: %q", b)
	}
	if got := testutil.Git(t, wt, "status", "--porcelain"); got != "" {
		t.Fatalf("worktree not clean: %q", got)
	}
	ex, _ := os.ReadFile(filepath.Join(proj, ".git", "info", "exclude"))
	if n := strings.Count(string(ex), "\n.incognito\n"); n != 1 {
		t.Fatalf("exclude entry count %d in %q", n, ex)
	}
	if code, out := run(t, wt, "worktree", "link"); code != 0 {
		t.Fatalf("not idempotent: %s", out)
	}
	if ex2, _ := os.ReadFile(filepath.Join(proj, ".git", "info", "exclude")); string(ex2) != string(ex) {
		t.Fatalf("exclude changed on rerun:\n%s\n---\n%s", ex, ex2)
	}
}

func TestWorktreeLinkRefusesRealFolder(t *testing.T) {
	_, proj, _ := linkedWithTree(t)
	wt2 := secondTree(t, proj)
	if err := os.Mkdir(filepath.Join(wt2, ".incognito"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _ := run(t, wt2, "worktree", "link"); code != 2 {
		t.Fatalf("want exit 2, got %d", code)
	}
	if fi, _ := os.Lstat(filepath.Join(wt2, ".incognito")); fi.Mode()&os.ModeSymlink != 0 {
		t.Fatal("real folder was replaced")
	}
}

func TestWorktreeLinkAllAndStatusAndUnlink(t *testing.T) {
	_, _, proj := linked(t)
	a, b := secondTree(t, proj), secondTree(t, proj)
	if code, out := run(t, proj, "worktree", "link", "--all"); code != 0 {
		t.Fatal(out)
	}
	for _, w := range []string{a, b} {
		if project.LayerState(w, filepath.Join(proj, ".incognito")) != project.LayerOK {
			t.Fatalf("%s not linked", w)
		}
	}
	code, out := run(t, a, "worktree", "status", "--json")
	if code != 0 || strings.Count(out, `"linked":true`) != 3 || !strings.Contains(out, `"branch":"feature`) {
		t.Fatalf("status: %d %s", code, out)
	}
	if code, out := run(t, a, "worktree", "unlink"); code != 0 {
		t.Fatal(out)
	}
	if _, err := os.Lstat(filepath.Join(a, ".incognito")); err == nil {
		t.Fatal("link not removed")
	}
	if _, err := os.Lstat(filepath.Join(b, ".incognito")); err != nil {
		t.Fatal("other worktree was touched")
	}
	if _, err := os.Stat(filepath.Join(proj, ".incognito", ".git")); err != nil {
		t.Fatal("primary notes were touched")
	}
}

func TestWorktreeLinkFromNestedFolderOfWorktree(t *testing.T) {
	_, _, proj := linked(t)
	wt := secondTree(t, proj)
	nested := filepath.Join(wt, "pkg", "deep")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, out := run(t, nested, "link"); code != 0 {
		t.Fatalf("link from nested dir of a worktree: %s", out)
	}
	if project.LayerState(wt, filepath.Join(proj, ".incognito")) != project.LayerOK {
		t.Fatal("layer missing at the worktree root")
	}
}

func TestCommandsFromLinkedWorktree(t *testing.T) {
	home, proj, wt := linkedWithTree(t)
	_ = home
	writeNote(t, proj, "a.md", "one")
	if code, out := run(t, wt, "sync"); code != 0 {
		t.Fatalf("sync: %s", out)
	}
	if got := testutil.Git(t, filepath.Join(proj, ".incognito"), "status", "--porcelain"); got != "" {
		t.Fatalf("sync from worktree left notes dirty: %q", got)
	}
	code, out := run(t, wt, "status", "--json")
	if code != 0 || !strings.Contains(out, `"linked":true`) || !strings.Contains(out, `"name":"demo"`) {
		t.Fatalf("status: %d %s", code, out)
	}
	if code, out := run(t, wt, "doctor"); code != 0 {
		t.Fatalf("doctor: %s", out)
	}
	if code, out := run(t, wt, "adapters", "apply", "--tool", "claude"); code != 0 {
		t.Fatalf("adapters: %s", out)
	}
	if code, _ := run(t, wt, "unlink"); code != 2 {
		t.Fatalf("unlink in a linked worktree must refuse, got %d", code)
	}
	if code, out := run(t, wt, "adopt", wt); code == 0 {
		t.Fatalf("adopt in a linked worktree must refuse: %s", out)
	}
}

func TestGuardHooksFromLinkedWorktreeLandInCommonDir(t *testing.T) {
	_, proj, wt := linkedWithTree(t)
	if code, out := run(t, wt, "guard", "install"); code != 0 {
		t.Fatal(out)
	}
	for _, h := range []string{"pre-commit", "pre-push"} {
		if _, err := os.Stat(filepath.Join(proj, ".git", "hooks", h)); err != nil {
			t.Fatalf("%s not in the common hooks dir", h)
		}
	}
	if code, out := run(t, wt, "guard", "check", "--staged"); code != 0 {
		t.Fatalf("guard check: %s", out)
	}
}

func TestDoctorWarnsOnWorktreeWithoutLayer(t *testing.T) {
	_, _, proj := linked(t)
	secondTree(t, proj)
	code, out := run(t, proj, "doctor")
	if code != 0 || !strings.Contains(out, "worktree-layer") || !strings.Contains(out, "worktree link") {
		t.Fatalf("doctor: %d %s", code, out)
	}
	if code, _ := run(t, proj, "worktree", "link", "--all"); code != 0 {
		t.Fatal("link --all failed")
	}
	_, out = run(t, proj, "doctor")
	if !strings.Contains(out, "[ok] demo worktree-layer") {
		t.Fatalf("still warns: %s", out)
	}
}

func TestUnlinkPrimaryDropsWorktreeLinks(t *testing.T) {
	_, proj, wt := linkedWithTree(t)
	if code, out := run(t, proj, "unlink"); code != 0 {
		t.Fatal(out)
	}
	if _, err := os.Lstat(filepath.Join(wt, ".incognito")); err == nil {
		t.Fatal("dangling link left behind")
	}
}

func TestPostCheckoutHookCreatesLayerForNewWorktree(t *testing.T) {
	_, _, proj := linked(t)
	bin := testutil.Binary(t)
	hook := filepath.Join(proj, ".git", "hooks", "post-checkout")
	user := "#!/bin/sh\necho user-hook\n"
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte(user), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if code, out := run(t, proj, "worktree", "hook", "install", "--bin", bin); code != 0 {
			t.Fatal(out)
		}
	}
	b, _ := os.ReadFile(hook)
	if strings.Count(string(b), "git-incognito-worktree:start") != 1 || !strings.Contains(string(b), "echo user-hook") {
		t.Fatalf("hook:\n%s", b)
	}
	wt := filepath.Join(t.TempDir(), "auto")
	testutil.Git(t, proj, "worktree", "add", "-q", "-b", "auto", wt)
	if project.LayerState(wt, filepath.Join(proj, ".incognito")) != project.LayerOK {
		t.Fatal("hook did not link the new worktree")
	}
	if code, out := run(t, proj, "worktree", "hook", "uninstall"); code != 0 {
		t.Fatal(out)
	}
	b, _ = os.ReadFile(hook)
	if string(b) != user {
		t.Fatalf("user content changed:\n%s", b)
	}
}

func TestScopedLayerInMonorepoPackage(t *testing.T) {
	home, _, proj := linked(t)
	pkg := filepath.Join(proj, "packages", "api")
	if err := os.MkdirAll(filepath.Join(pkg, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "src", "main.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, proj, "add", ".")
	testutil.Git(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "pkg")
	if code, out := run(t, filepath.Join(pkg, "src"), "link", "--scope", "packages/api"); code != 0 {
		t.Fatal(out)
	}
	if _, err := os.Stat(filepath.Join(pkg, ".incognito", ".git")); err != nil {
		t.Fatal("scoped notes missing")
	}
	if got := testutil.Git(t, proj, "status", "--porcelain"); got != "" {
		t.Fatalf("repo not clean: %q", got)
	}
	reg, _ := os.ReadFile(filepath.Join(home, "store", "registry.yml"))
	if !strings.Contains(string(reg), "scope: packages/api") || !strings.Contains(string(reg), "name: demo-packages-api") {
		t.Fatalf("registry:\n%s", reg)
	}
	// From a folder inside the package the package layer wins over the root.
	code, out := run(t, filepath.Join(pkg, "src"), "status", "--json")
	if code != 0 || !strings.Contains(out, "demo-packages-api") {
		t.Fatalf("status: %d %s", code, out)
	}
	code, out = run(t, proj, "status", "--json")
	if code != 0 || strings.Contains(out, "packages-api") {
		t.Fatalf("root status picked the package: %s", out)
	}
	if code, out := run(t, proj, "doctor"); code != 0 {
		t.Fatalf("doctor: %s", out)
	}
	wt := secondTree(t, proj)
	if code, out := run(t, wt, "worktree", "link"); code != 0 {
		t.Fatal(out)
	}
	if project.LayerState(filepath.Join(wt, "packages", "api"), filepath.Join(pkg, ".incognito")) != project.LayerOK {
		t.Fatal("scoped layer not linked in worktree")
	}
}

func TestScopeRefusesEscapes(t *testing.T) {
	testutil.NeedsSymlinks(t)
	_, _, proj := linked(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(proj, "evil")); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"../x", "/abs", ".", "evil"} {
		if code, _ := run(t, proj, "link", "--scope", s); code == 0 {
			t.Fatalf("scope %q accepted", s)
		}
	}
}

func TestLinkFromNestedFolderUsesRepoRoot(t *testing.T) {
	testutil.Setup(t)
	remote := testutil.BareRemote(t)
	proj := testutil.Project(t, "mono")
	nested := filepath.Join(proj, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, out := run(t, nested, "init", "--remote", remote); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, nested, "link"); code != 0 {
		t.Fatal(out)
	}
	if _, err := os.Stat(filepath.Join(proj, ".incognito", ".git")); err != nil {
		t.Fatal("layer not at the repo root")
	}
	for _, args := range [][]string{{"status"}, {"sync"}, {"doctor"}, {"adapters", "apply", "--tool", "claude"}, {"guard", "check", "--staged"}} {
		if code, out := run(t, nested, args...); code != 0 {
			t.Fatalf("%v from nested folder: %s", args, out)
		}
	}
	if code, out := run(t, nested, "unlink"); code != 0 {
		t.Fatal(out)
	}
}

func TestPointerImportsTrackedAgentsFile(t *testing.T) {
	testutil.Setup(t)
	remote := testutil.BareRemote(t)
	proj := testutil.Project(t, "demo")
	if err := os.WriteFile(filepath.Join(proj, "AGENTS.md"), []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, proj, "add", "AGENTS.md")
	testutil.Git(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "agents")
	run(t, proj, "init", "--remote", remote)
	for i := 0; i < 2; i++ {
		if code, out := run(t, proj, "link"); code != 0 {
			t.Fatal(out)
		}
	}
	b, _ := os.ReadFile(filepath.Join(proj, "CLAUDE.local.md"))
	if strings.Count(string(b), "@AGENTS.md") != 1 {
		t.Fatalf("pointer:\n%s", b)
	}
}

func TestPointerSkipsImportWithoutAgentsFile(t *testing.T) {
	_, _, proj := linked(t)
	b, _ := os.ReadFile(filepath.Join(proj, "CLAUDE.local.md"))
	if strings.Contains(string(b), "@AGENTS.md") {
		t.Fatalf("unexpected import:\n%s", b)
	}
}
