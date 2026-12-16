package testutil

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/glincker/git-incognito/internal/git"
)

// Setup isolates git config and points GITINCOGNITO_HOME at a temp dir.
func Setup(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	t.Setenv("GITINCOGNITO_HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GITINCOGNITO_SYNC_DEBOUNCE_SECS", "0")
	return home
}

var (
	goEnvOnce sync.Once
	goEnvVals []string
)

// IsolateHome points HOME at an empty temp dir. Registry paths under the user
// home are stored as "~/...", and on Windows the temp dir lives under the home,
// so a test that changes HOME after linking would no longer find its project.
// The Go build env is pinned first so a test that builds the binary still hits
// the real caches.
func IsolateHome(t *testing.T) {
	t.Helper()
	goEnvOnce.Do(func() {
		out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE", "GOPATH").Output()
		if err == nil {
			goEnvVals = strings.Split(strings.ReplaceAll(strings.TrimSpace(string(out)), "\r", ""), "\n")
		}
	})
	if len(goEnvVals) == 3 {
		t.Setenv("GOCACHE", goEnvVals[0])
		t.Setenv("GOMODCACHE", goEnvVals[1])
		t.Setenv("GOPATH", goEnvVals[2])
	}
	fake := t.TempDir()
	t.Setenv("HOME", fake)
	t.Setenv("USERPROFILE", fake)
}

func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git.Run(dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func BareRemote(t *testing.T) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), "r.git")
	Git(t, "", "init", "-q", "--bare", "-b", "main", d)
	return d
}

// Project makes a git repo with one commit, path resolved through symlinks.
func Project(t *testing.T, name string) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	d, _ = filepath.EvalSymlinks(d)
	Git(t, d, "init", "-q", "-b", "main")
	Git(t, d, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init")
	return d
}

var (
	binOnce sync.Once
	binPath string
	binErr  error
)

// Binary builds the CLI once per test process so hook tests run the real thing.
func Binary(t *testing.T) string {
	t.Helper()
	binOnce.Do(func() {
		rootOut, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}").Output()
		if err != nil {
			binErr = err
			return
		}
		root := strings.TrimSpace(string(rootOut))
		dir, err := os.MkdirTemp("", "gi-bin-")
		if err != nil {
			binErr = err
			return
		}
		binPath = filepath.Join(dir, "git-incognito")
		cmd := exec.Command("go", "build", "-o", binPath, "./cmd/git-incognito")
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			binErr = fmt.Errorf("build: %v: %s", err, out)
		}
	})
	if binErr != nil {
		t.Fatal(binErr)
	}
	return binPath
}
