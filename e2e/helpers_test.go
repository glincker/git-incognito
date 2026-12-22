package e2e

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

//go:embed all:testdata/hello-project
var fixtureFS embed.FS

var cliBin string

func TestMain(m *testing.M) {
	tempDir := ""
	if bin := os.Getenv("GITINCOGNITO_E2E_BIN"); bin != "" {
		cliBin = bin
	} else {
		_, file, _, _ := runtime.Caller(0)
		root := filepath.Dir(filepath.Dir(file))
		dir, err := os.MkdirTemp("", "git-incognito-e2e-")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		tempDir = dir
		cliBin = filepath.Join(dir, "git-incognito")
		if runtime.GOOS == "windows" {
			cliBin += ".exe"
		}
		cmd := exec.Command("go", "build", "-o", cliBin, "./cmd/git-incognito")
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "build git-incognito: %v\n%s", err, out)
			os.RemoveAll(tempDir)
			os.Exit(1)
		}
	}
	code := m.Run()
	if tempDir != "" {
		os.RemoveAll(tempDir)
	}
	os.Exit(code)
}

type testEnv struct {
	home string
	env  []string
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	return envWithHome(t, filepath.Join(t.TempDir(), "home"))
}

func envWithHome(t *testing.T, home string) *testEnv {
	t.Helper()
	for _, d := range []string{
		home,
		filepath.Join(home, ".config"),
		filepath.Join(home, ".local", "share"),
		filepath.Join(home, ".local", "state"),
		filepath.Join(home, ".cache"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || isolatedKey(k) {
			continue
		}
		env = append(env, kv)
	}
	overrides := map[string]string{
		"HOME":                            home,
		"USERPROFILE":                     home,
		"XDG_CONFIG_HOME":                 filepath.Join(home, ".config"),
		"XDG_DATA_HOME":                   filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME":                  filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME":                  filepath.Join(home, ".cache"),
		"GIT_CONFIG_GLOBAL":               os.DevNull,
		"GIT_CONFIG_NOSYSTEM":             "1",
		"GITINCOGNITO_SYNC_DEBOUNCE_SECS": "0",
	}
	keys := make([]string, 0, len(overrides))
	for k := range overrides {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		env = append(env, k+"="+overrides[k])
	}
	return &testEnv{home: home, env: env}
}

func isolatedKey(k string) bool {
	switch k {
	case "HOME", "USERPROFILE":
		return true
	}
	for _, prefix := range []string{"GIT_", "GITINCOGNITO_", "XDG_"} {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

func (e *testEnv) with(kv ...string) []string {
	out := append([]string(nil), e.env...)
	return append(out, kv...)
}

// runProcess runs a command and returns its exit code and both streams. A
// non-exit error is a test failure.
func runProcess(t *testing.T, env []string, dir, name, stdin string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	if err == nil {
		return 0, out.String(), errb.String()
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), out.String(), errb.String()
	}
	t.Fatalf("run %s %v: %v (stdout=%s stderr=%s)", name, args, err, out.String(), errb.String())
	return 1, "", ""
}

func cli(t *testing.T, env []string, dir, stdin string, args ...string) (int, string) {
	t.Helper()
	code, out, errb := runProcess(t, env, dir, cliBin, stdin, args...)
	return code, out + errb
}

func mustCLI(t *testing.T, env []string, dir string, args ...string) string {
	t.Helper()
	code, out := cli(t, env, dir, "", args...)
	if code != 0 {
		t.Fatalf("git-incognito %v: exit %d\n%s", args, code, out)
	}
	return out
}

func runGit(t *testing.T, env []string, dir string, args ...string) (int, string) {
	t.Helper()
	code, out, errb := runProcess(t, env, dir, "git", "", args...)
	return code, out + errb
}

func mustGit(t *testing.T, env []string, dir string, args ...string) string {
	t.Helper()
	code, out := runGit(t, env, dir, args...)
	if code != 0 {
		t.Fatalf("git %v in %s: exit %d\n%s", args, dir, code, out)
	}
	return strings.TrimSpace(out)
}

func commitAll(t *testing.T, env []string, dir, message string) {
	t.Helper()
	mustGit(t, env, dir, "add", "-A")
	mustGit(t, env, dir, "-c", "user.name=e2e", "-c", "user.email=e2e@example.invalid", "commit", "-q", "-m", message)
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func copyFixture(t *testing.T, dst string) {
	t.Helper()
	sub, err := fs.Sub(fixtureFS, "testdata/hello-project")
	if err != nil {
		t.Fatal(err)
	}
	err = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return os.MkdirAll(dst, 0o755)
		}
		target := filepath.Join(dst, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := fs.ReadFile(sub, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func initFixtureProject(t *testing.T, env []string, dir string) {
	t.Helper()
	copyFixture(t, dir)
	mustGit(t, env, dir, "init", "-q", "-b", "main")
	commitAll(t, env, dir, "chore: hello fixture")
}

func newProject(t *testing.T, env []string) string {
	t.Helper()
	proj := filepath.Join(t.TempDir(), "hello-project")
	initFixtureProject(t, env, proj)
	return proj
}

func newBareRemote(t *testing.T, env []string) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "notes.git")
	mustGit(t, env, filepath.Dir(remote), "init", "--bare", "-q", "-b", "main", remote)
	return remote
}

// initLinked creates a private store and links proj, returning the bare notes
// remote.
func initLinked(t *testing.T, env []string, proj string, guard bool) string {
	t.Helper()
	remote := newBareRemote(t, env)
	mustCLI(t, env, proj, "init", "--remote", remote)
	args := []string{"link"}
	if guard {
		args = append(args, "--guard")
	}
	mustCLI(t, env, proj, args...)
	return remote
}

var teamFiles = []string{
	"AGENTS.md",
}

func snapshotTeamFiles(t *testing.T, proj string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, rel := range teamFiles {
		out[rel] = readFile(t, filepath.Join(proj, filepath.FromSlash(rel)))
	}
	return out
}

func assertTeamFiles(t *testing.T, proj string, before map[string]string) {
	t.Helper()
	for rel, want := range before {
		if got := readFile(t, filepath.Join(proj, filepath.FromSlash(rel))); got != want {
			t.Errorf("tracked team file %s changed:\nwant %q\ngot  %q", rel, want, got)
		}
	}
}

const (
	privateRuleBody   = "PRIVATE_RULE_MARKER: Keep private release notes verified. Never publish the private release checksum before the backup catalog has been checked.\n"
	privatePromptBody = "PRIVATE_PROMPT_MARKER: Review the staged diff for private leaks and risky permission changes.\n"
	privateSkillDesc  = "PRIVATE_SKILL_DESCRIPTION"
	privateSkillBody  = "PRIVATE_SKILL_BODY"
)

func writePrivateNotes(t *testing.T, proj string) {
	t.Helper()
	notes := filepath.Join(proj, ".incognito")
	writeFile(t, filepath.Join(notes, "rules", "private-rule.md"), privateRuleBody)
	writeFile(t, filepath.Join(notes, "prompts", "review.md"), privatePromptBody)
	writeFile(t, filepath.Join(notes, "skills", "private-skill", "SKILL.md"),
		"---\nname: private-skill\ndescription: "+privateSkillDesc+"\n---\n"+privateSkillBody+"\n")
	writeFile(t, filepath.Join(notes, "devcontainer", "mine", "devcontainer.json"),
		`{"name":"private-mine","image":"mcr.microsoft.com/devcontainers/base:bookworm"}`+"\n")
}

func parseJSON[T any](t *testing.T, out string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	return v
}

func requireSymlinks(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Symlink("target", filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}
