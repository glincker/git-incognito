package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/testutil"
)

func guardedProj(t *testing.T) string {
	t.Helper()
	_, proj := mcpLinked(t)
	return proj
}

func forceStage(t *testing.T, proj string) {
	t.Helper()
	p := filepath.Join(proj, "pkg", ".incognito", "plan.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("copied\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, proj, "add", "-f", "pkg/.incognito/plan.md")
}

func guardTool(t *testing.T, proj, args string) map[string]any {
	t.Helper()
	r := serve(t, proj, nil, hello, call("1", "guard_check", args))
	return r[1]["result"].(map[string]any)
}

func TestMCPGuardCheckCleanAndLeak(t *testing.T) {
	proj := guardedProj(t)
	res := guardTool(t, proj, `{}`)
	sc := res["structuredContent"].(map[string]any)
	if res["isError"] != false || sc["ok"] != true || sc["mode"] != "staged" || sc["schema"] != float64(guard.ReportSchema) {
		t.Fatalf("clean project must report ok: %v", res)
	}

	forceStage(t, proj)
	sc = guardTool(t, proj, `{}`)["structuredContent"].(map[string]any)
	f := sc["findings"].([]any)
	if sc["ok"] != false || len(f) != 1 || f[0].(map[string]any)["kind"] != guard.KindNotesPath {
		t.Fatalf("staged leak must be found: %v", sc)
	}
}

func TestMCPGuardCheckRange(t *testing.T) {
	proj := guardedProj(t)
	base := testutil.Git(t, proj, "rev-parse", "HEAD")
	forceStage(t, proj)
	testutil.Git(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-m", "chore: copy")
	rng := strings.TrimSpace(base) + "..HEAD"
	sc := guardTool(t, proj, `{"range":"`+rng+`"}`)["structuredContent"].(map[string]any)
	if sc["mode"] != "range" || sc["ok"] != false {
		t.Fatalf("range leak must be found: %v", sc)
	}
}

func TestMCPGuardCheckBadArgs(t *testing.T) {
	proj := guardedProj(t)
	for _, args := range []string{`{"range":"nope"}`, `{"range":"--output=x..HEAD"}`, `{"mode":"all"}`} {
		if res := guardTool(t, proj, args); res["isError"] != true {
			t.Fatalf("%s must be an error: %v", args, res)
		}
	}
}
