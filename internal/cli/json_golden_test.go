package cli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
