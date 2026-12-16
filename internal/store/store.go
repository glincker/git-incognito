package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
)

func CentralDir(home string) string { return filepath.Join(home, "store") }

func DedicatedDir(home, name string) string { return filepath.Join(home, "dedicated", name) }

func RegistryPath(home string) string { return filepath.Join(CentralDir(home), "registry.yml") }

func Branch(name string) string { return "proj/" + name }

func Exists(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func Remote(dir string) string {
	out, _ := git.Run(dir, "remote", "get-url", "origin")
	return out
}

// CheckRemote keeps a remote from being read as a git option.
func CheckRemote(remote string) error {
	if remote == "" || strings.HasPrefix(remote, "-") {
		return errors.New("invalid remote " + `"` + remote + `"`)
	}
	return nil
}

// Init creates a store with a seed commit on main and pushes it, so the
// remote's HEAD never dangles. Safe to call again.
func Init(dir, remote, seedFile, seedBody string) error {
	if Exists(dir) {
		return nil
	}
	if err := CheckRemote(remote); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if _, err := git.Run(dir, "init", "-q", "-b", "main"); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, seedFile), []byte(seedBody), 0o644); err != nil {
		return err
	}
	if _, err := git.Run(dir, "add", "-A"); err != nil {
		return err
	}
	if err := git.Commit(dir, "chore: init store"); err != nil {
		return err
	}
	if _, err := git.Run(dir, "remote", "add", "origin", "--", remote); err != nil {
		return err
	}
	_, err := git.Run(dir, "push", "-q", "-u", "origin", "main")
	return err
}

func Clone(dir, remote string) error {
	if err := CheckRemote(remote); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	_, err := git.Run("", "clone", "-q", "--", remote, dir)
	return err
}

// AddWorktree checks out branch at path: local branch first, then the remote
// branch (restore). A missing branch is created as a fresh orphan only when
// allowNew is set (first link), so restore can never replace lost notes with
// an empty branch.
func AddWorktree(storeDir, branch, path string, allowNew bool) error {
	// Never prune: that would drop registrations of worktrees this call did not
	// create. Only a stale entry for this exact path is overridden with -f.
	add := []string{"worktree", "add", "-q"}
	if staleRegistration(storeDir, path) {
		add = append(add, "-f")
	}
	_, fetchErr := git.Run(storeDir, "fetch", "-q", "origin")
	var err error
	switch {
	case git.HasRef(storeDir, "refs/heads/"+branch):
		_, err = git.Run(storeDir, append(add, path, branch)...)
	case git.HasRef(storeDir, "refs/remotes/origin/"+branch):
		_, err = git.Run(storeDir, append(add, "--track", "-b", branch, path, "origin/"+branch)...)
	case !allowNew && fetchErr != nil:
		return errors.New("cannot reach the store remote and branch is missing: " + branch)
	case !allowNew:
		return errors.New("branch is missing in the store: " + branch)
	default:
		_, err = git.Run(storeDir, append(add, "--orphan", "-b", branch, path)...)
	}
	return err
}

// CommitRegistry commits registry.yml on main and pushes best effort.
func CommitRegistry(dir, msg string) error {
	if _, err := git.Run(dir, "add", "registry.yml"); err != nil {
		return err
	}
	if _, err := git.Run(dir, "diff", "--cached", "--quiet"); err == nil {
		return nil
	}
	if err := git.Commit(dir, msg); err != nil {
		return err
	}
	_, _ = git.Run(dir, "push", "-q", "origin", "main")
	return nil
}

// staleRegistration reports a registered worktree at path whose folder is gone.
func staleRegistration(storeDir, path string) bool {
	if _, err := os.Stat(path); err == nil {
		return false
	}
	out, err := git.Run(storeDir, "worktree", "list", "--porcelain")
	if err != nil {
		return false
	}
	want := resolveParent(path)
	for _, l := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(l, "worktree "); ok && resolveParent(p) == want {
			return true
		}
	}
	return false
}

// resolveParent resolves symlinks in the parent so /var and /private/var match.
func resolveParent(p string) string {
	p = filepath.Clean(p)
	if d, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		return filepath.Join(d, filepath.Base(p))
	}
	return p
}
