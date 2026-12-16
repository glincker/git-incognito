package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func plantedProject(t *testing.T) (proj, token string) {
	t.Helper()
	_, _, proj = linked(t)
	write(t, proj, ".incognito/plan.md", "private launch plan\n")
	code, out := run(t, proj, "canary", "plant", "--file", ".incognito/plan.md", "--json")
	if code != 0 {
		t.Fatal(out)
	}
	var rep struct {
		Canaries []struct{ Token string }
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil || len(rep.Canaries) != 1 {
		t.Fatal(out, err)
	}
	return proj, rep.Canaries[0].Token
}

func TestCanaryCheckStagedAndRange(t *testing.T) {
	proj, tok := plantedProject(t)
	if code, out := run(t, proj, "canary", "check", "--staged"); code != 0 {
		t.Fatal(code, out)
	}
	base := testutil.Git(t, proj, "rev-parse", "HEAD")
	write(t, proj, "pub.txt", "copied "+tok+"\n")
	testutil.Git(t, proj, "add", "pub.txt")
	code, out := run(t, proj, "canary", "check", "--staged", "--json")
	if code != 2 || !strings.Contains(out, tok) || strings.Contains(out, "copied") || !strings.Contains(out, `"schema":1`) {
		t.Fatal(code, out)
	}
	commit(t, proj, "add pub")
	code, out = run(t, proj, "canary", "check", "--range", strings.TrimSpace(base)+"..HEAD")
	if code != 2 || strings.Contains(out, "copied") {
		t.Fatal(code, out)
	}
	if code, _ := run(t, proj, "canary", "check", "--range", "HEAD..HEAD"); code != 0 {
		t.Fatal("empty range must be clean")
	}
}

func TestCanaryCheckPathsAndList(t *testing.T) {
	proj, tok := plantedProject(t)
	write(t, proj, "leak.txt", "x "+tok)
	write(t, proj, "ok.txt", "nothing here")
	if code, _ := run(t, proj, "canary", "check", "ok.txt"); code != 0 {
		t.Fatal("clean file flagged")
	}
	if code, _ := run(t, proj, "canary", "check", "leak.txt"); code != 2 {
		t.Fatal("leak not found")
	}
	code, out := run(t, proj, "canary", "list", "--json")
	if code != 0 || !strings.Contains(out, tok) || strings.Contains(out, "private launch plan") {
		t.Fatal(out)
	}
	if code, out := run(t, proj, "canary", "remove", tok); code != 0 {
		t.Fatal(out)
	}
	if code, _ := run(t, proj, "canary", "check", "leak.txt"); code != 0 {
		t.Fatal("removed token still flagged")
	}
}

func TestCanaryPlantRefusesOutsideAndTracked(t *testing.T) {
	_, _, proj := linked(t)
	write(t, proj, "README.md", "public\n")
	if code, _ := run(t, proj, "canary", "plant", "--file", "README.md"); code != 1 {
		t.Fatal("outside notes accepted")
	}
	outside := filepath.Join(t.TempDir(), "x.md")
	_ = os.WriteFile(outside, []byte("x"), 0o644)
	if err := os.Symlink(outside, filepath.Join(proj, ".incognito", "esc.md")); err == nil {
		if code, _ := run(t, proj, "canary", "plant", "--file", ".incognito/esc.md"); code != 1 {
			t.Fatal("symlink escape accepted")
		}
	}
	if b, _ := os.ReadFile(outside); string(b) != "x" {
		t.Fatal("outside file modified")
	}
}
