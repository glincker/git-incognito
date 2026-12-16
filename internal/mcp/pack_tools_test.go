package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContextPackTool(t *testing.T) {
	s, root := newTestServer(t, ModeReadOnly, smallLimits())
	mustWrite(t, root, "runbooks/deploy.md", "# Deploy\nrun the release script then check health\n")
	mustWrite(t, root, "misc.md", "# Misc\ngardens and hedges\n")
	mustWrite(t, root, "canary.md", "# Canary\nrelease canary: deadbeef9999 marker\n")
	res := call(t, s, "context_pack", map[string]any{"task": "how to deploy the release", "budget": 200, "explain": true})
	assertSchema(t, s, "context_pack", res)
	sc := res["structuredContent"].(msg)
	if sc["used_tokens"].(float64) > 200 || sc["budget"] != 200.0 {
		t.Fatalf("budget not respected: %v", sc)
	}
	body, _ := sc["markdown"].(string)
	if !strings.Contains(body, "run the release script") || strings.Contains(body, "gardens") || strings.Contains(body, "deadbeef") {
		t.Fatalf("unexpected pack: %q", body)
	}
	if res = call(t, s, "context_pack", map[string]any{"task": ""}); res["isError"] != true {
		t.Fatal("empty task must be refused")
	}
	if res = call(t, s, "context_pack", map[string]any{"task": "x", "extra": 1}); res["isError"] != true {
		t.Fatal("unknown fields must be refused")
	}
	t.Setenv("GITINCOGNITO_PACK_MAX_BUDGET", "10")
	res = call(t, s, "context_pack", map[string]any{"task": "deploy release", "budget": 5000})
	if res["structuredContent"].(msg)["used_tokens"].(float64) > 10 {
		t.Fatal("server budget ceiling ignored")
	}
}

func TestNotesRelatedToolAndEscape(t *testing.T) {
	s, root := newTestServer(t, ModeReadOnly, smallLimits())
	mustWrite(t, root, "a.md", "# A\ninvoice worker queue retry\n")
	mustWrite(t, root, "b.md", "# B\ninvoice queue worker backlog\n")
	res := call(t, s, "notes_related", map[string]any{"path": "a.md"})
	assertSchema(t, s, "notes_related", res)
	rel := res["structuredContent"].(msg)["related"].([]any)
	if len(rel) != 1 || rel[0].(msg)["path"] != "b.md" {
		t.Fatalf("related %v", rel)
	}
	for _, bad := range []string{"../a.md", "/etc/hosts", ".git/config"} {
		if res = call(t, s, "notes_related", map[string]any{"path": bad}); res["isError"] != true {
			t.Fatalf("%q must be refused", bad)
		}
	}
	outside := t.TempDir()
	mustWrite(t, outside, "x.md", "# X\ninvoice worker queue outside\n")
	if err := os.Symlink(filepath.Join(outside, "x.md"), filepath.Join(root, "link.md")); err == nil {
		res = call(t, s, "notes_related", map[string]any{"path": "a.md"})
		if strings.Contains(text(res), "link.md") {
			t.Fatal("symlink escaped the notes folder")
		}
		if res = call(t, s, "notes_related", map[string]any{"path": "link.md"}); res["isError"] != true {
			t.Fatal("a symlinked note must be refused")
		}
	}
}
