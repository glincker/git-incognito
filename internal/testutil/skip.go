package testutil

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// NeedsSymlinks skips the test where symlinks cannot be created (Windows
// without the privilege). The test still runs everywhere else.
func NeedsSymlinks(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	target := filepath.Join(dir, "t")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "l")); err != nil {
		t.Skipf("symlinks unavailable on %s: %v", runtime.GOOS, err)
	}
}

// NeedsUnixPerms skips the test on Windows, where mode bits are not enforced.
func NeedsUnixPerms(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("file mode bits are not enforced on windows")
	}
}
