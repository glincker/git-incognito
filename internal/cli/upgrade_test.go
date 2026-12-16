package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func fakeRelease(t *testing.T, tag, payload string, tamper bool) *httptest.Server {
	t.Helper()
	var tb bytes.Buffer
	gz := gzip.NewWriter(&tb)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "git-incognito", Mode: 0o755, Size: int64(len(payload)), Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte(payload))
	tw.Close()
	gz.Close()
	name := fmt.Sprintf("git-incognito_%s_%s_%s.tar.gz", strings.TrimPrefix(tag, "v"), runtime.GOOS, runtime.GOARCH)
	sum := sha256.Sum256(tb.Bytes())
	hexsum := hex.EncodeToString(sum[:])
	if tamper {
		hexsum = strings.Repeat("0", 64)
	}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("/latest", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "assets": []map[string]string{
			{"name": name, "browser_download_url": srv.URL + "/a"},
			{"name": "checksums.txt", "browser_download_url": srv.URL + "/sums"},
		}})
	})
	mux.HandleFunc("/a", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(tb.Bytes()) })
	mux.HandleFunc("/sums", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%s  %s\n", hexsum, name)
	})
	return srv
}

func upgradeSetup(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("windows is untested")
	}
	exe := filepath.Join(t.TempDir(), "git-incognito")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldAPI, oldExe := upgradeAPI, executablePath
	upgradeAPI = srv.URL + "/latest"
	executablePath = func() (string, error) { return exe, nil }
	t.Cleanup(func() { upgradeAPI, executablePath = oldAPI, oldExe })
	return exe
}

func runUpgrade(args ...string) (int, string) {
	var out, errb bytes.Buffer
	code := RunIn(os.TempDir(), append([]string{"upgrade"}, args...), &out, &errb)
	return code, out.String() + errb.String()
}

func TestUpgradeReplacesBinary(t *testing.T) {
	exe := upgradeSetup(t, fakeRelease(t, "v9.9.9", "new-binary", false))
	code, out := runUpgrade("--json")
	if code != 0 || !strings.Contains(out, `"upgraded":true`) {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new-binary" {
		t.Fatalf("binary not replaced: %q", b)
	}
}

func TestUpgradeCheckDoesNotInstall(t *testing.T) {
	exe := upgradeSetup(t, fakeRelease(t, "v9.9.9", "new-binary", false))
	code, out := runUpgrade("--check", "--json")
	if code != 0 || !strings.Contains(out, `"update_available":true`) || !strings.Contains(out, `"upgraded":false`) {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("check must not modify the binary")
	}
}

func TestUpgradeRejectsBadChecksum(t *testing.T) {
	exe := upgradeSetup(t, fakeRelease(t, "v9.9.9", "new-binary", true))
	code, out := runUpgrade()
	if code == 0 || !strings.Contains(out, "checksum mismatch") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("binary must stay untouched")
	}
}

func TestUpgradeUpToDate(t *testing.T) {
	upgradeSetup(t, fakeRelease(t, "v0.0.0", "x", false))
	code, out := runUpgrade()
	if code != 0 || !strings.Contains(out, "up to date") {
		t.Fatalf("code=%d out=%s", code, out)
	}
}

func TestPackageManagerHintAndSemver(t *testing.T) {
	if h := packageManagerHint("/opt/homebrew/Cellar/git-incognito/0.1.0/bin/git-incognito"); !strings.Contains(h, "brew upgrade") {
		t.Fatalf("hint=%q", h)
	}
	if packageManagerHint("/home/u/.local/bin/git-incognito") != "" {
		t.Fatal("plain path must not be managed")
	}
	if !semverLess("dev", "v0.1.0") || !semverLess("v0.1.9", "v0.2.0") || semverLess("v1.0.0", "v0.9.9") || semverLess("v0.1.0", "v0.1.0") {
		t.Fatal("semver compare wrong")
	}
}

func TestDetectNodeInstall(t *testing.T) {
	cases := []struct{ path, manager string }{
		{"/usr/local/lib/node_modules/git-incognito/node_modules/git-incognito-linux-x64/bin/git-incognito", "npm"},
		{"/Users/u/.nvm/versions/node/v20.1.0/lib/node_modules/git-incognito-darwin-arm64/bin/git-incognito", "npm"},
		{`C:\Users\u\AppData\Roaming\npm\node_modules\git-incognito-win32-x64\git-incognito.exe`, "npm"},
		{"/home/u/.local/share/pnpm/global/5/.pnpm/git-incognito-linux-x64@1.0.0/node_modules/git-incognito-linux-x64/bin/git-incognito", "pnpm"},
		{"/home/u/.config/yarn/global/node_modules/git-incognito-linux-x64/bin/git-incognito", "yarn"},
		{"/home/u/.yarn/berry/cache/x/node_modules/git-incognito/bin/git-incognito", "yarn"},
		{"/home/u/.bun/install/global/node_modules/git-incognito-linux-x64/bin/git-incognito", "bun"},
		{"/home/u/.local/bin/git-incognito", ""},
		{"/opt/homebrew/Cellar/git-incognito/0.1.0/bin/git-incognito", ""},
	}
	for _, tc := range cases {
		n, ok := detectNodeInstall(tc.path)
		if ok != (tc.manager != "") || n.Manager != tc.manager {
			t.Errorf("%s: got %q ok=%v want %q", tc.path, n.Manager, ok, tc.manager)
		}
	}
}

func TestUpgradeRefusesNodeInstallViaSymlink(t *testing.T) {
	testutil.NeedsSymlinks(t)
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on windows")
	}
	srv := fakeRelease(t, "v9.9.9", "new-binary", false)
	dir := t.TempDir()
	real := filepath.Join(dir, "lib", "node_modules", "git-incognito-linux-x64", "bin", "git-incognito")
	if err := os.MkdirAll(filepath.Dir(real), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(real, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "bin", "git-incognito")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	upgradeSetup(t, srv)
	executablePath = func() (string, error) { return link, nil }
	code, out := runUpgrade("--json")
	if code != 2 || !strings.Contains(out, `"manager":"npm"`) || !strings.Contains(out, "npm update -g git-incognito") || !strings.Contains(out, `"ok":false`) {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if b, _ := os.ReadFile(real); string(b) != "old" {
		t.Fatal("binary must stay untouched")
	}
	if code, out = runUpgrade(); code != 2 || !strings.Contains(out, "npm update -g git-incognito") {
		t.Fatalf("text code=%d out=%s", code, out)
	}
}
