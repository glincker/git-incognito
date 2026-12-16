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
