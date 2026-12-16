package cli_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func TestDemoBlocksLeakAndCleansUp(t *testing.T) {
	home := testutil.Setup(t)
	before, _ := os.ReadDir(home)
	code, out := run(t, t.TempDir(), "demo", "--json")
	if code != 0 {
		t.Fatalf("demo failed: %s", out)
	}
	var r struct {
		OK, Blocked, Kept bool
		Dir               string
		Steps             []struct{ Name string }
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatal(err, out)
	}
	if !r.OK || !r.Blocked || r.Kept || r.Dir != "" || len(r.Steps) < 5 {
		t.Fatalf("bad report: %s", out)
	}
	if strings.Contains(out, "gizmo") {
		t.Fatal("note content leaked into output")
	}
	after, _ := os.ReadDir(home)
	if len(after) != len(before) {
		t.Fatal("demo touched the user's state dir")
	}
}

func TestDemoKeep(t *testing.T) {
	testutil.Setup(t)
	code, out := run(t, t.TempDir(), "demo", "--keep", "--json")
	if code != 0 {
		t.Fatal(out)
	}
	var r struct{ Dir string }
	_ = json.Unmarshal([]byte(out), &r)
	if r.Dir == "" {
		t.Fatal("no dir reported")
	}
	defer os.RemoveAll(r.Dir)
	if _, err := os.Stat(r.Dir); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("GITINCOGNITO_HOME"); strings.HasPrefix(got, r.Dir) {
		t.Fatal("env not restored")
	}
}
