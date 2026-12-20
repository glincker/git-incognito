package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func TestGuardInstallRefusesExposedHooksPath(t *testing.T) {
	testutil.Setup(t)
	testutil.IsolateHome(t)
	proj := testutil.Project(t, "demo")
	dir := filepath.Join(proj, ".husky")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, proj, "config", "core.hooksPath", ".husky")
	code, out := run(t, proj, "guard", "install")
	if code != 2 {
		t.Fatalf("want exit 2, got %d: %s", code, out)
	}
	if !strings.Contains(out, "git-incognito guard check --staged") || !strings.Contains(out, "core.hooksPath") {
		t.Fatalf("message lacks the line to add: %s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "pre-commit")); err == nil {
		t.Fatal("wrote into the exposed hooks folder")
	}
	if _, err := os.Stat(filepath.Join(proj, ".git", "hooks", "pre-commit")); err == nil {
		t.Fatal("wrote into .git/hooks that git ignores")
	}
}

func TestGuardInstallWritesIntoIgnoredHuskyFolderAndWarns(t *testing.T) {
	testutil.Setup(t)
	testutil.IsolateHome(t)
	proj := testutil.Project(t, "demo")
	dir := filepath.Join(proj, ".husky", "_")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, proj, "config", "core.hooksPath", ".husky/_")
	code, out := run(t, proj, "guard", "install")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !strings.Contains(out, "warning:") {
		t.Fatalf("no warning shown: %s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "pre-commit")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".git", "hooks", "pre-commit")); err == nil {
		t.Fatal("wrote into .git/hooks that git ignores")
	}
}
