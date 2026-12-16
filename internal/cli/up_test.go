package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func userPolicy(remote string) string {
	return "[store]\nremote = \"" + filepath.ToSlash(remote) + "\"\n[private]\nadopt = [\"notes\", \"rules\"]\nglobs = [\"scratch/**\"]\n" +
		"[guard]\nwords = [\"falcon-internal\"]\nmin_matches = 2\n[adapters]\nenable = [\"claude\"]\n"
}

func TestPolicyCommands(t *testing.T) {
	home := testutil.Setup(t)
	proj := testutil.Project(t, "demo")
	writeFile(t, filepath.Join(home, "incognito.toml"), "[guard]\nwords = [\"alpha-internal\"]\n")
	writeFile(t, filepath.Join(proj, ".incognito", "incognito.toml"), "[guard]\nwords = [\"beta-secret\"]\nbogus = 1\n")
	code, out := run(t, proj, "policy", "lint")
	if code != 1 || !strings.Contains(out, "incognito.toml:3: error: unknown key guard.bogus") {
		t.Fatalf("lint: %d %s", code, out)
	}
	writeFile(t, filepath.Join(proj, ".incognito", "incognito.toml"), "[guard]\nwords = [\"beta-secret\"]\n")
	if code, out := run(t, proj, "policy", "lint", "--json"); code != 0 || !strings.Contains(out, `"ok":true`) {
		t.Fatalf("lint json: %d %s", code, out)
	}
	code, out = run(t, proj, "policy", "explain")
	if code != 0 || !strings.Contains(out, `guard.words = ["alpha-internal", "beta-secret"]  (user `) || !strings.Contains(out, "+ project") {
		t.Fatalf("explain: %d %s", code, out)
	}
	_, first := run(t, proj, "policy", "digest")
	if !strings.Contains(first, "first digest stored") {
		t.Fatal(first)
	}
	if _, again := run(t, proj, "policy", "digest"); strings.Contains(again, "changed") || strings.Contains(again, "first") {
		t.Fatalf("digest not stable: %s", again)
	}
	writeFile(t, filepath.Join(proj, ".incognito", "incognito.toml"), "[guard]\nwords = [\"beta-secret\", \"gamma-corp\"]\n")
	if _, ch := run(t, proj, "policy", "digest", "--json"); !strings.Contains(ch, `"changed":true`) {
		t.Fatalf("change not visible: %s", ch)
	}
}

func TestUpDryRunWritesNothing(t *testing.T) {
	home := testutil.Setup(t)
	remote := testutil.BareRemote(t)
	proj := testutil.Project(t, "demo")
	writeFile(t, filepath.Join(home, "incognito.toml"), userPolicy(remote))
	writeFile(t, filepath.Join(proj, "notes", "a.md"), "a note that is private")
	code, out := run(t, proj, "up", "--dry-run")
	if code != 0 {
		t.Fatal(out)
	}
	for _, want := range []string{"todo  store", "todo  link", "todo  adopt notes", "todo  adapters"} {
		if !strings.Contains(out, want) {
			t.Errorf("plan lacks %q:\n%s", want, out)
		}
	}
	for _, p := range []string{filepath.Join(home, "store"), filepath.Join(proj, ".incognito"), filepath.Join(proj, "CLAUDE.local.md")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("dry run created %s", p)
		}
	}
	if _, err := os.Stat(filepath.Join(proj, "notes", "a.md")); err != nil {
		t.Fatal("dry run touched the folder")
	}
}

func TestUpEndToEndAndIdempotent(t *testing.T) {
	home := testutil.Setup(t)
	remote := testutil.BareRemote(t)
	proj := testutil.Project(t, "demo")
	writeFile(t, filepath.Join(home, "incognito.toml"), userPolicy(remote))
	writeFile(t, filepath.Join(proj, "notes", "a.md"), "a note that is private")
	writeFile(t, filepath.Join(proj, "rules", "style.md"), "always be terse")
	tracked := testutil.Git(t, proj, "ls-files")

	if code, out := run(t, proj, "up"); code != 0 {
		t.Fatalf("up: %d %s", code, out)
	}
	for _, p := range []string{
		filepath.Join(proj, ".incognito", "notes", "a.md"),
		filepath.Join(proj, ".incognito", "rules", "style.md"),
		filepath.Join(proj, ".claude", "rules", "style.md"),
		filepath.Join(home, "state", "demo.policy.digest"),
	} {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("missing %s", p)
		}
	}
	if _, err := os.Stat(filepath.Join(proj, "notes")); err == nil {
		t.Error("original folder should be gone after a verified push")
	}
	if got := testutil.Git(t, proj, "ls-files"); got != tracked {
		t.Fatalf("up changed tracked files: %q", got)
	}
	if hooks := testutil.Git(t, proj, "rev-parse", "--git-path", "hooks/pre-push"); hooks == "" {
		t.Fatal("no hook path")
	}
	if code, out := run(t, proj, "guard", "words", "list"); code != 0 || !strings.Contains(out, "falcon-internal") {
		t.Fatalf("policy words not in the registry: %s", out)
	}
	if testutil.Git(t, remote, "branch", "--list", "proj/demo") == "" {
		t.Fatal("notes branch not pushed to the private remote")
	}

	code, out := run(t, proj, "up", "--json")
	if code != 0 {
		t.Fatal(out)
	}
	var rep struct {
		OK    bool `json:"ok"`
		Steps []struct{ Name, Action string }
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil || !rep.OK {
		t.Fatalf("%v %s", err, out)
	}
	for _, s := range rep.Steps {
		if s.Action == "done" && s.Name != "adapters" {
			t.Errorf("rerun redid %s", s.Name)
		}
	}
	if code, out := run(t, proj, "up", "--dry-run"); code != 0 || strings.Contains(out, "todo  store") || strings.Contains(out, "todo  link") || strings.Contains(out, "todo  adopt") {
		t.Fatalf("plan after up should be quiet: %s", out)
	}
}

func TestUpRefusesProjectRemote(t *testing.T) {
	home := testutil.Setup(t)
	remote := testutil.BareRemote(t)
	proj := testutil.Project(t, "demo")
	testutil.Git(t, proj, "remote", "add", "origin", remote)
	writeFile(t, filepath.Join(home, "incognito.toml"), userPolicy(remote))
	if code, out := run(t, proj, "up"); code != 2 {
		t.Fatalf("want exit 2, got %d: %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(home, "store")); err == nil {
		t.Fatal("store created despite shared remote")
	}
}
