package cli_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func TestAdaptersValidate(t *testing.T) {
	testutil.Setup(t)
	testutil.IsolateHome(t)
	dir := t.TempDir()
	good := filepath.Join(dir, "good.toml")
	adPut(t, good, "id = \"mytool\"\nname = \"My tool\"\nstatus = \"experimental\"\n\n[[target]]\nsource = \"rules\"\nmode = \"file\"\npath = \".mytool/{name}.md\"\n")
	bad := filepath.Join(dir, "bad.toml")
	adPut(t, bad, "id = \"mytool\"\nname = \"My tool\"\nstatus = \"stable\"\n\n[[target]]\nsource = \"rules\"\npath = \"notes.md\"\n")

	if code, out := run(t, dir, "adapters", "validate", good); code != 0 || !strings.Contains(out, "ok ") {
		t.Fatalf("good file: %d %s", code, out)
	}
	code, out := run(t, dir, "adapters", "validate", bad)
	if code != 1 || !strings.Contains(out, "bad.toml:5:") {
		t.Fatalf("bad file: %d %s", code, out)
	}
	code, out = run(t, dir, "adapters", "validate", bad, "--json")
	var rep struct {
		OK   bool `json:"ok"`
		Line int  `json:"line"`
	}
	if code != 1 || json.Unmarshal([]byte(out), &rep) != nil || rep.OK || rep.Line != 5 {
		t.Fatalf("bad json: %d %s", code, out)
	}
	if code, _ := run(t, dir, "adapters", "validate", filepath.Join(dir, "missing.toml")); code != 1 {
		t.Fatalf("missing file code %d", code)
	}
}

func TestAdaptersSchemaPrintsJSON(t *testing.T) {
	testutil.Setup(t)
	testutil.IsolateHome(t)
	code, out := run(t, t.TempDir(), "adapters", "schema")
	var m map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &m) != nil || m["$schema"] == nil {
		t.Fatalf("schema: %d %s", code, out)
	}
}
