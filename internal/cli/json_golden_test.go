package cli_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/cli"
	"github.com/glincker/git-incognito/internal/testutil"
)

// keyPaths lists every JSON key path in v, with [] for array elements, so a
// golden list pins field names without pinning values.
func keyPaths(prefix string, v any, into map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			p := k
			if prefix != "" {
				p = prefix + "." + k
			}
			into[p] = true
			keyPaths(p, child, into)
		}
	case []any:
		for _, child := range x {
			keyPaths(prefix+"[]", child, into)
		}
	}
}

func jsonKeys(t *testing.T, cwd string, args ...string) []string {
	t.Helper()
	var out, errb bytes.Buffer
	cli.RunIn(cwd, append(args, "--json"), &out, &errb)
	var v any
	if err := json.Unmarshal(out.Bytes(), &v); err != nil {
		t.Fatalf("%v: not JSON: %q (%v)", args, out.String(), err)
	}
	set := map[string]bool{}
	keyPaths("", v, set)
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TestJSONFieldsAreStable pins the --json field names documented in
// docs/json-schema.md. A rename or removal here is a breaking change for
// scripts and for pkg/incognito: update the doc and the changelog with it.
func TestJSONFieldsAreStable(t *testing.T) {
	_, _, proj := linked(t)
	notes := filepath.Join(proj, ".incognito", "plans")
	if err := os.MkdirAll(notes, 0o755); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("# Orchid rollout\n\n## Cutover\n\n")
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&b, "Step %d of the orchid cutover moves shard %d behind balancer %d.\n", i, i*7, i*13)
	}
	if err := os.WriteFile(filepath.Join(notes, "rollout.md"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"version", []string{"version"}, []string{"commit", "date", "go_version", "version"}},
		{"status", []string{"status"}, []string{"[].ahead", "[].behind", "[].diverged", "[].dirty", "[].linked", "[].name", "[].path"}},
		{"guard check", []string{"guard", "check", "--staged"}, []string{"findings", "index", "mode", "ok", "schema"}},
		{"guard scan", []string{"guard", "scan"}, []string{"files_scanned", "findings", "mode", "ok", "schema"}},
		{"guard index", []string{"guard", "index"}, []string{"fingerprints", "keyed", "notes", "ok", "project", "skipped"}},
		{"guard words", []string{"guard", "words", "list"}, []string{"ok", "words"}},
		{"guard block", []string{"guard", "block", "list"}, []string{"block", "ok"}},
		{"pack", []string{"pack", "orchid cutover"}, []string{
			"budget", "bytes_per_token", "candidates", "items", "items[].heading", "items[].line", "items[].path",
			"items[].signals", "items[].signals.bm25", "items[].signals.bm25_rank", "items[].signals.fresh_rank", "items[].signals.path_rank",
			"items[].signals.path_score", "items[].signals.score",
			"items[].text", "items[].tier", "items[].tokens", "schema", "sections_indexed", "task", "used_tokens",
		}},
		{"lint", []string{"lint"}, []string{"files_scanned", "findings", "ok", "schema"}},
		{"canary list", []string{"canary", "list"}, []string{"canaries", "ok", "schema"}},
		{"adapters status", []string{"adapters", "status"}, []string{"entries", "ok", "schema", "shadowing"}},
		{"policy digest", []string{"policy", "digest"}, []string{"changed", "digest", "ok", "previous", "schema", "version"}},
		{"mcp config", []string{"mcp", "config"}, []string{"args", "command", "name", "transport"}},
		{"sync", []string{"sync"}, []string{"[].committed", "[].name", "[].pushed", "[].pulled"}},
		{"worktree status", []string{"worktree", "status"}, []string{"[].branch", "[].dirty", "[].linked", "[].path", "[].primary"}},
		{"doctor", []string{"doctor"}, []string{"[].level", "[].name", "[].detail", "[].project"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jsonKeys(t, proj, tc.args...)
			slices.Sort(tc.want)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("%v\n got:  %q\n want: %q", tc.args, got, tc.want)
			}
		})
	}
}

// TestJSONLifecycleAndErrorFields pins the setup commands and the error envelope.
func TestJSONLifecycleAndErrorFields(t *testing.T) {
	home := testutil.Setup(t)
	remote := testutil.BareRemote(t)
	proj := testutil.Project(t, "golden")
	_ = home
	check := func(name string, want []string, args ...string) {
		t.Helper()
		got := jsonKeys(t, proj, args...)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("%s %v\n got:  %q\n want: %q", name, args, got, want)
		}
	}
	// Before init: the error envelope.
	check("error", []string{"code", "error", "ok"}, "status")
	check("init", []string{"ok", "remote", "store"}, "init", "--remote", remote)
	// link prints the registry row, whose keys are capitalized (no json tags).
	check("link", []string{"ok", "project", "project.Branch", "project.Guard", "project.Guard.Block", "project.Guard.Words",
		"project.Name", "project.Path", "project.Remote", "project.Scope", "project.Store"}, "link")
	check("unlink", []string{"branch_kept", "ok", "unlinked"}, "unlink")
}

var updateGolden = flag.Bool("update-golden", false, "rewrite internal/cli/testdata/golden/*.keys")

// goldenKeys compares the JSON key paths printed by a command with
// testdata/golden/<name>.keys. Run `go test ./internal/cli -run Golden -update-golden`
// to rewrite the files, then review the diff: a removed or renamed key is a
// breaking change for scripts.
func goldenKeys(t *testing.T, name, out string) {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &v); err != nil {
		t.Fatalf("%s: not JSON: %q (%v)", name, out, err)
	}
	set := map[string]bool{}
	keyPaths("", v, set)
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	got := strings.Join(keys, "\n") + "\n"
	path := filepath.Join("testdata", "golden", name+".keys")
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: missing golden file %s, run with -update-golden", name, path)
	}
	if string(want) != got {
		t.Fatalf("%s: JSON keys changed\n got:\n%s want:\n%s", name, got, want)
	}
}

// runGolden runs a command with --json, checks the exit code and pins the keys.
func runGolden(t *testing.T, name, cwd string, wantCode int, args ...string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := cli.RunIn(cwd, append(args, "--json"), &out, &errb)
	if code != wantCode {
		t.Fatalf("%s: exit %d, want %d: %s%s", name, code, wantCode, out.String(), errb.String())
	}
	goldenKeys(t, name, out.String())
}

func TestExitCodeValues(t *testing.T) {
	if cli.ExitOK != 0 || cli.ExitError != 1 || cli.ExitUnsafe != 2 {
		t.Fatalf("exit codes are part of the contract: %d %d %d", cli.ExitOK, cli.ExitError, cli.ExitUnsafe)
	}
	var out, errb bytes.Buffer
	if code := cli.RunIn(t.TempDir(), []string{"nosuchcommand"}, &out, &errb); code != cli.ExitError {
		t.Fatalf("unknown command exit %d", code)
	}
}

// TestJSONGoldenAttest covers attest create, verify and publish.
func TestJSONGoldenAttest(t *testing.T) {
	k := newKey(t)
	proj, _, base := attestRepo(t)
	remote := testutil.BareRemote(t)
	testutil.Git(t, proj, "remote", "add", "origin", remote)
	rng := base + "..HEAD"
	runGolden(t, "attest-create", proj, cli.ExitOK, "attest", "create", "--range", rng, "--key", k.priv)
	runGolden(t, "attest-verify", proj, cli.ExitOK, "attest", "verify", "--range", rng, "--allowed-signers", k.signers)
	runGolden(t, "attest-publish", proj, cli.ExitOK, "attest", "publish", "--remote", "origin")
	runGolden(t, "attest-publish-error", proj, cli.ExitError, "attest", "publish")
}

func TestJSONGoldenBench(t *testing.T) {
	benchEnv(t)
	dir := t.TempDir()
	base := filepath.Join(dir, "base.json")
	runGolden(t, "bench-guard", dir, cli.ExitOK, "bench", "guard", "--seed", "4", "--write-baseline", base)
	runGolden(t, "bench-guard-check", dir, cli.ExitOK, "bench", "guard", "--check-baseline", base)
}

func TestJSONGoldenUpAdoptToggleRestore(t *testing.T) {
	_, _, proj := linked(t)
	runGolden(t, "up-dry-run", proj, cli.ExitOK, "up", "--dry-run")
	runGolden(t, "restore", proj, cli.ExitOK, "restore")
	runGolden(t, "off", proj, cli.ExitOK, "off")
	runGolden(t, "off-again", proj, cli.ExitOK, "off")
	runGolden(t, "on", proj, cli.ExitOK, "on")
	runGolden(t, "on-again", proj, cli.ExitOK, "on")
	write(t, proj, "oldnotes/a.md", "one\n")
	runGolden(t, "adopt", proj, cli.ExitOK, "adopt", "oldnotes")
	runGolden(t, "adopt-error", proj, cli.ExitError, "adopt")
}

func TestJSONGoldenHooks(t *testing.T) {
	_, _, proj := linked(t)
	dir := t.TempDir()
	runGolden(t, "hooks-install", proj, cli.ExitOK, "hooks", "install",
		"--settings", filepath.Join(dir, "settings.json"), "--plist", filepath.Join(dir, "a.plist"))
}

func TestJSONGoldenWorktreeLink(t *testing.T) {
	_, _, proj := linked(t)
	wt := secondTree(t, proj)
	runGolden(t, "worktree-link", wt, cli.ExitOK, "worktree", "link")
}

func TestJSONGoldenCanaryCheck(t *testing.T) {
	proj, tok := plantedProject(t)
	runGolden(t, "canary-check-clean", proj, cli.ExitOK, "canary", "check", "--staged")
	write(t, proj, "pub.txt", "copied "+tok+"\n")
	testutil.Git(t, proj, "add", "pub.txt")
	runGolden(t, "canary-check-hit", proj, cli.ExitUnsafe, "canary", "check", "--staged")
}

// TestEnvVarsAreDocumented fails when the code reads a GITINCOGNITO_ variable
// that docs/env.md does not list, or when the page lists one the code no
// longer reads.
func TestEnvVarsAreDocumented(t *testing.T) {
	root := filepath.Join("..", "..")
	name := regexp.MustCompile(`GITINCOGNITO_[A-Z][A-Z0-9_]*[A-Z0-9]`)
	inCode := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || strings.Contains(p, filepath.Join("internal", "testutil")) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, loc := range name.FindAllIndex(b, -1) {
			// A wildcard such as GITINCOGNITO_SCAN_* names a family, not a variable.
			if loc[1] < len(b) && b[loc[1]] == '_' {
				continue
			}
			inCode[string(b[loc[0]:loc[1]])] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(root, "docs", "env.md"))
	if err != nil {
		t.Fatal(err)
	}
	inDocs := map[string]bool{}
	for _, m := range name.FindAll(page, -1) {
		inDocs[string(m)] = true
	}
	if len(inCode) < 50 {
		t.Fatalf("found only %d variables in the code, the scan is broken", len(inCode))
	}
	for v := range inCode {
		if !inDocs[v] {
			t.Errorf("%s is read by the code but missing from docs/env.md", v)
		}
	}
	for v := range inDocs {
		if !inCode[v] {
			t.Errorf("%s is listed in docs/env.md but no code reads it", v)
		}
	}
}
