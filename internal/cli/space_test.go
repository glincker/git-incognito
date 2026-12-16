package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

const spaceMarker = "CLEARTEXT-MARKER-7f3a"

// The core promise: after create, add, seal and sync, no clear text of a
// space exists anywhere in the private repo history, locally or on the remote.
func TestSpaceClearTextNeverReachesHistory(t *testing.T) {
	_, remote, proj := linked(t)
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)

	if code, out := run(t, proj, "space", "keygen"); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, proj, "space", "create", "team"); code != 0 {
		t.Fatal(out)
	}
	notes := filepath.Join(proj, ".incognito")
	clear := filepath.Join(notes, "spaces", "team")
	if err := os.WriteFile(filepath.Join(clear, "plan.md"), []byte(spaceMarker+" plan"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Add a second teammate key, then seal and sync twice.
	other := filepath.Join(t.TempDir(), "other.key")
	if code, out := run(t, proj, "space", "keygen", "--out", other); code != 0 {
		t.Fatal(out)
	}
	raw, _ := os.ReadFile(other)
	recipient := strings.TrimSpace(strings.TrimPrefix(strings.SplitN(string(raw), "\n", 2)[0], "# public key:"))
	if code, out := run(t, proj, "space", "add", "team", recipient); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, proj, "space", "seal", "team"); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, proj, "sync", "--force"); code != 0 {
		t.Fatal(out)
	}
	if err := os.WriteFile(filepath.Join(clear, "second.md"), []byte(spaceMarker+" two"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := run(t, proj, "space", "seal", "team"); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, proj, "sync", "--force"); code != 0 {
		t.Fatal(out)
	}

	for name, dir := range map[string]string{"notes repo": notes, "remote": remote} {
		hist := testutil.Git(t, dir, "log", "--all", "-p", "--format=%H%n%s")
		if strings.Contains(hist, spaceMarker) {
			t.Fatalf("%s history holds clear text", name)
		}
		names := testutil.Git(t, dir, "log", "--all", "--name-only", "--format=")
		if strings.Contains(names, "spaces/") || strings.Contains(names, "plan.md") {
			t.Fatalf("%s history lists clear paths:\n%s", name, names)
		}
		if !strings.Contains(names, "sealed/team/") {
			t.Fatalf("%s history lacks sealed output:\n%s", name, names)
		}
	}
	if _, err := os.Stat(filepath.Join(clear, "plan.md")); err != nil {
		t.Fatal("clear note should stay in the working folder")
	}

	code, out := run(t, proj, "space", "doctor")
	if code != 0 {
		t.Fatalf("doctor failed:\n%s", out)
	}
	code, out = run(t, proj, "space", "list", "--json")
	var rows []struct {
		Name       string `json:"name"`
		Recipients int    `json:"recipients"`
		Files      int    `json:"files"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 || rows[0].Recipients != 2 || rows[0].Files != 2 {
		t.Fatalf("list: %d %s", code, out)
	}
}

func TestSpaceDoctorFailsWhenClearTextIsTracked(t *testing.T) {
	_, _, proj := linked(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	run(t, proj, "space", "keygen")
	if code, out := run(t, proj, "space", "create", "team"); code != 0 {
		t.Fatal(out)
	}
	notes := filepath.Join(proj, ".incognito")
	f := filepath.Join(notes, "spaces", "team", "leak.md")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, notes, "add", "-f", "spaces/team/leak.md")
	if code, out := run(t, proj, "space", "doctor"); code == 0 {
		t.Fatalf("doctor should fail:\n%s", out)
	}
}
