package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackCommand(t *testing.T) {
	_, _, proj := linked(t)
	notes := filepath.Join(proj, ".incognito")
	if err := os.WriteFile(filepath.Join(notes, "deploy.md"), []byte("# Deploy\nrun the release script then check health\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(notes, "garden.md"), []byte("# Garden\nhedges and roses\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := run(t, proj, "pack", "deploy the release", "--budget", "100", "--explain")
	if code != 0 || !strings.Contains(out, "run the release script") || strings.Contains(out, "hedges and roses [") {
		t.Fatalf("code %d out %q", code, out)
	}
	if !strings.Contains(out, "included:") {
		t.Fatalf("explain missing: %q", out)
	}
	code, out = run(t, proj, "pack", "deploy", "--json", "--budget", "100")
	var res struct {
		Budget int `json:"budget"`
		Used   int `json:"used_tokens"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &res) != nil || res.Budget != 100 || res.Used > 100 {
		t.Fatalf("json code %d out %q", code, out)
	}
	if code, _ = run(t, proj, "pack"); code == 0 {
		t.Fatal("missing task must fail")
	}
	if code, _ = run(t, proj, "pack", "x", "--format", "yaml"); code == 0 {
		t.Fatal("bad format must fail")
	}
}

func TestPackEvalCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GITINCOGNITO_HOME", home)
	code, out := run(t, home, "pack", "eval", "--fixtures", "../pack/testdata/eval", "--json")
	var rep struct {
		Queries int `json:"queries"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &rep) != nil || rep.Queries != 12 {
		t.Fatalf("code %d out %q", code, out)
	}
	if code, _ = run(t, home, "pack", "eval"); code == 0 {
		t.Fatal("fixtures flag is required")
	}
}
