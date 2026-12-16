package project_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/testutil"
)

func needSh(t *testing.T) {
	t.Helper()
	testutil.NeedsUnixPerms(t)
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "hooks", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func commit(root string) error {
	_, err := git.Run(root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x")
	return err
}

func readLog(t *testing.T, p string) string {
	t.Helper()
	b, _ := os.ReadFile(p)
	return string(b)
}

func TestChainsShellHooksAndStaysIdempotent(t *testing.T) {
	needSh(t)
	testutil.Setup(t)
	root := testutil.Project(t, "p")
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv("GI_TEST_LOG", log)
	hook := filepath.Join(root, ".git", "hooks", "pre-commit")
	put(t, hook, fixture(t, "lefthook-pre-commit"))
	bin := testutil.Binary(t)
	for i := 0; i < 2; i++ {
		env, err := project.InstallGuardReport(root, bin)
		if err != nil {
			t.Fatal(err)
		}
		if env.Manager != project.ManagerLefthook {
			t.Fatalf("manager %q", env.Manager)
		}
	}
	b, _ := os.ReadFile(hook)
	if strings.Count(string(b), "git-incognito-guard:start") != 1 || !strings.Contains(string(b), "ran-lefthook") {
		t.Fatalf("hook:\n%s", b)
	}
	if err := commit(root); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readLog(t, log), "ran-lefthook") {
		t.Fatal("original hook did not run")
	}
}

func TestWrapsNonShellHookAndRestoresIt(t *testing.T) {
	needSh(t)
	if _, err := exec.LookPath("perl"); err != nil {
		t.Skip("no perl")
	}
	testutil.Setup(t)
	root := testutil.Project(t, "p")
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv("GI_TEST_LOG", log)
	dir := filepath.Join(root, ".git", "hooks")
	orig := fixture(t, "precommit-framework")
	put(t, filepath.Join(dir, "pre-commit"), orig)
	bin := testutil.Binary(t)
	for i := 0; i < 2; i++ {
		if err := project.InstallGuard(root, bin); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "pre-commit.gi-orig")); string(b) != orig {
		t.Fatalf("original not kept intact:\n%s", b)
	}
	if err := commit(root); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readLog(t, log), "ran-precommit-framework") {
		t.Fatal("original hook did not run")
	}
	if project.GuardHookState(root) != project.HookOK {
		t.Fatal("state not ok")
	}
	if err := project.RemoveGuard(root); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "pre-commit")); string(b) != orig {
		t.Fatalf("original not restored:\n%s", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "pre-push")); err == nil {
		t.Fatal("our own pre-push should be gone")
	}
}

func TestPrePushStdinReachesNextHook(t *testing.T) {
	needSh(t)
	testutil.Setup(t)
	root := testutil.Project(t, "p")
	stdin := filepath.Join(t.TempDir(), "stdin")
	t.Setenv("GI_TEST_STDIN", stdin)
	put(t, filepath.Join(root, ".git", "hooks", "pre-push"), fixture(t, "lfs-pre-push"))
	if err := project.InstallGuard(root, testutil.Binary(t)); err != nil {
		t.Fatal(err)
	}
	remote := testutil.BareRemote(t)
	testutil.Git(t, root, "remote", "add", "origin", remote)
	// A second commit so the push is a plain update, not a new ref only.
	if err := commit(root); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, root, "push", "-q", "origin", "main")
	got := readLog(t, stdin)
	if !strings.Contains(got, "refs/heads/main") {
		t.Fatalf("pre-push stdin lost, next hook saw %q", got)
	}
}

func TestRefusesTrackedHooksPath(t *testing.T) {
	needSh(t)
	testutil.Setup(t)
	root := testutil.Project(t, "p")
	hook := filepath.Join(root, ".husky", "pre-commit")
	orig := fixture(t, "husky-v4-pre-commit")
	put(t, hook, orig)
	testutil.Git(t, root, "add", ".husky")
	testutil.Git(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "husky")
	testutil.Git(t, root, "config", "core.hooksPath", ".husky")
	err := project.InstallGuard(root, testutil.Binary(t))
	if !errors.Is(err, project.ErrTrackedHooksPath) {
		t.Fatalf("want ErrTrackedHooksPath, got %v", err)
	}
	if b, _ := os.ReadFile(hook); string(b) != orig {
		t.Fatal("tracked hook was modified")
	}
	if err := project.InstallCheckout(root, testutil.Binary(t)); !errors.Is(err, project.ErrTrackedHooksPath) {
		t.Fatalf("checkout hook: %v", err)
	}
}

func TestRefusesUntrackedButNotIgnoredHooksPath(t *testing.T) {
	testutil.Setup(t)
	root := testutil.Project(t, "p")
	if err := os.MkdirAll(filepath.Join(root, "hooks-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, root, "config", "core.hooksPath", "hooks-dir")
	if err := project.InstallGuard(root, testutil.Binary(t)); !errors.Is(err, project.ErrTrackedHooksPath) {
		t.Fatalf("got %v", err)
	}
}

func TestAllowsIgnoredHuskyV9FolderWithWarning(t *testing.T) {
	needSh(t)
	testutil.Setup(t)
	root := testutil.Project(t, "p")
	put(t, filepath.Join(root, ".husky", "_", ".gitignore"), "*\n")
	testutil.Git(t, root, "config", "core.hooksPath", ".husky/_")
	env, err := project.InstallGuardReport(root, testutil.Binary(t))
	if err != nil {
		t.Fatal(err)
	}
	if env.Manager != project.ManagerHusky || len(env.Warnings) == 0 {
		t.Fatalf("env %+v", env)
	}
	if _, err := os.Stat(filepath.Join(root, ".husky", "_", "pre-commit")); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultHooksFolderIsNotExposed(t *testing.T) {
	testutil.Setup(t)
	root := testutil.Project(t, "p")
	env, err := project.InspectHooks(root)
	if err != nil || env.Exposed || env.Manager != project.ManagerNone {
		t.Fatalf("env %+v err %v", env, err)
	}
}

func TestDetectsHuskyAndPreCommitFixtures(t *testing.T) {
	testutil.Setup(t)
	root := testutil.Project(t, "p")
	dir := filepath.Join(root, ".git", "hooks")
	put(t, filepath.Join(dir, "pre-commit"), fixture(t, "precommit-framework"))
	if env, _ := project.InspectHooks(root); env.Manager != project.ManagerPreCommit {
		t.Fatalf("manager %q", env.Manager)
	}
	put(t, filepath.Join(dir, "pre-commit"), fixture(t, "husky-v4-pre-commit"))
	if env, _ := project.InspectHooks(root); env.Manager != project.ManagerHusky {
		t.Fatalf("manager %q", env.Manager)
	}
}
