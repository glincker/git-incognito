package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func init() { commands["upgrade"] = cmdUpgrade }

const maxDownload = 200 << 20

// Seams for tests: the release API endpoint and the running binary path.
var (
	upgradeAPI     = "https://api.github.com/repos/glincker/git-incognito/releases/latest"
	executablePath = os.Executable
)

type releaseInfo struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

type upgradeResult struct {
	Current         string `json:"current"`
	Latest          string `json:"latest"`
	UpdateAvailable bool   `json:"update_available"`
	Upgraded        bool   `json:"upgraded"`
}

// nodeInstall describes a binary that lives inside a Node package manager store.
type nodeInstall struct{ Manager, Hint string }

// detectNodeInstall reports npm, pnpm, yarn or bun installs from the resolved executable path.
func detectNodeInstall(exe string) (nodeInstall, bool) {
	p := strings.ToLower(strings.ReplaceAll(exe, "\\", "/"))
	switch {
	case strings.Contains(p, "/.pnpm/"), strings.Contains(p, "/pnpm/global/"):
		return nodeInstall{"pnpm", "pnpm update -g git-incognito"}, true
	case strings.Contains(p, "/.bun/install/"):
		return nodeInstall{"bun", "bun update -g git-incognito"}, true
	case strings.Contains(p, "/.yarn/"), strings.Contains(p, "/yarn/global/"):
		return nodeInstall{"yarn", "yarn global upgrade git-incognito"}, true
	case strings.Contains(p, "/node_modules/"):
		return nodeInstall{"npm", "npm update -g git-incognito"}, true
	}
	return nodeInstall{}, false
}

func refuseNodeInstall(c *Ctx, exe string, n nodeInstall) error {
	msg := fmt.Sprintf("installed by %s (%s), run: %s (pnpm: pnpm update -g git-incognito, yarn: yarn global upgrade git-incognito, bun: bun update -g git-incognito)", n.Manager, exe, n.Hint)
	if c.JSON {
		_ = json.NewEncoder(c.Out).Encode(map[string]any{"ok": false, "error": msg, "code": ExitUnsafe, "manager": n.Manager})
	} else {
		fmt.Fprintln(c.Err, "error:", msg)
	}
	return quietExit{ExitUnsafe}
}

func cmdUpgrade(c *Ctx, args []string) error {
	fs := c.flags("upgrade")
	check := fs.Bool("check", false, "only report whether a newer release exists")
	if err := fs.Parse(args); err != nil {
		return err
	}
	exe, err := executablePath()
	if err != nil {
		return err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	if n, ok := detectNodeInstall(exe); ok && !*check {
		return refuseNodeInstall(c, exe, n)
	}
	if hint := packageManagerHint(exe); hint != "" && !*check {
		return Unsafe("installed by a package manager (%s), run: %s", exe, hint)
	}
	rel, err := fetchLatest()
	if err != nil {
		return err
	}
	res := upgradeResult{Current: currentVersion().Version, Latest: rel.Tag}
	res.UpdateAvailable = semverLess(res.Current, rel.Tag)
	if !res.UpdateAvailable || *check {
		c.Emit(res, upgradeLine(res, *check))
		return nil
	}
	if err := installRelease(rel, exe); err != nil {
		return err
	}
	res.Upgraded = true
	c.Emit(res, upgradeLine(res, false))
	return nil
}

func upgradeLine(r upgradeResult, check bool) string {
	switch {
	case r.Upgraded:
		return fmt.Sprintf("upgraded %s -> %s", r.Current, r.Latest)
	case r.UpdateAvailable && check:
		return fmt.Sprintf("update available: %s -> %s (run: git incognito upgrade)", r.Current, r.Latest)
	default:
		return fmt.Sprintf("up to date (%s)", r.Current)
	}
}

// packageManagerHint returns the upgrade command when the binary is owned by a package manager.
func packageManagerHint(exe string) string {
	p := filepath.ToSlash(exe)
	switch {
	case strings.Contains(p, "/Cellar/"), strings.Contains(p, "/homebrew/"), strings.Contains(p, "/linuxbrew/"):
		return "brew upgrade git-incognito"
	case strings.Contains(p, "/scoop/"):
		return "scoop update git-incognito"
	case strings.HasPrefix(p, "/usr/bin/"):
		return "your system package manager (apt, dnf or yum) to upgrade git-incognito"
	}
	return ""
}

func httpGet(url string, limit int64) ([]byte, error) {
	cl := &http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "git-incognito-upgrade")
	req.Header.Set("Accept", "application/vnd.github+json, application/octet-stream")
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("download too large")
	}
	return b, nil
}

func fetchLatest() (*releaseInfo, error) {
	b, err := httpGet(upgradeAPI, 4<<20)
	if err != nil {
		return nil, err
	}
	var rel releaseInfo
	if err := json.Unmarshal(b, &rel); err != nil || rel.Tag == "" {
		return nil, errors.New("unexpected release response")
	}
	return &rel, nil
}

// semverLess reports whether a is older than b. Unparsable versions (dev builds) count as oldest.
func semverLess(a, b string) bool {
	pa, pb := semverParts(a), semverParts(b)
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return false
}

func semverParts(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	for i, s := range strings.SplitN(v, ".", 3) {
		n, err := strconv.Atoi(s)
		if err != nil {
			return [3]int{}
		}
		out[i] = n
	}
	return out
}

func installRelease(rel *releaseInfo, exe string) error {
	ver := strings.TrimPrefix(rel.Tag, "v")
	ext := ".tar.gz"
	bin := "git-incognito"
	if runtime.GOOS == "windows" {
		ext, bin = ".zip", "git-incognito.exe"
	}
	archive := fmt.Sprintf("git-incognito_%s_%s_%s%s", ver, runtime.GOOS, runtime.GOARCH, ext)
	var archURL, sumURL string
	for _, a := range rel.Assets {
		switch a.Name {
		case archive:
			archURL = a.URL
		case "checksums.txt":
			sumURL = a.URL
		}
	}
	if archURL == "" || sumURL == "" {
		return fmt.Errorf("release %s has no %s or checksums.txt", rel.Tag, archive)
	}
	sums, err := httpGet(sumURL, 1<<20)
	if err != nil {
		return err
	}
	want := checksumFor(string(sums), archive)
	if want == "" {
		return fmt.Errorf("no checksum listed for %s", archive)
	}
	data, err := httpGet(archURL, maxDownload)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("checksum mismatch for %s, nothing was installed", archive)
	}
	newBin, err := extractBinary(data, ext, bin)
	if err != nil {
		return err
	}
	return replaceBinary(exe, newBin)
}

func checksumFor(sums, name string) string {
	for _, line := range strings.Split(sums, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0])
		}
	}
	return ""
}

func extractBinary(data []byte, ext, bin string) ([]byte, error) {
	if ext == ".zip" {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if f.Name == bin {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(io.LimitReader(rc, maxDownload))
			}
		}
		return nil, fmt.Errorf("%s not found in archive", bin)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("%s not found in archive", bin)
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeReg && h.Name == bin {
			return io.ReadAll(io.LimitReader(tr, maxDownload))
		}
	}
}

// replaceBinary writes next to the target and renames over it, so a failure never leaves a half written binary.
func replaceBinary(exe string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".git-incognito-upgrade-*")
	if err != nil {
		return fmt.Errorf("cannot write next to %s (try INSTALL_DIR or reinstall): %w", exe, err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		old := exe + ".old"
		_ = os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			return err
		}
	}
	return os.Rename(tmp.Name(), exe)
}
