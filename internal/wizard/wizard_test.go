package wizard

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogCoversManyTools(t *testing.T) {
	if n := ToolCount(); n < 20 {
		t.Fatalf("only %d tools", n)
	}
}

func TestExcludeLine(t *testing.T) {
	if got := ExcludeLine(Finding{Path: ".cursor", Dir: true}); got != "/.cursor/" {
		t.Fatal(got)
	}
	if got := ExcludeLine(Finding{Path: "CLAUDE.md"}); got != "/CLAUDE.md" {
		t.Fatal(got)
	}
}

func dcRepo(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	for _, a := range [][]string{{"init", "-q"}} {
		if out, err := exec.Command("git", append([]string{"-C", d}, a...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	return d
}

func dcFind(fs []Finding, path string) *Finding {
	for i := range fs {
		if fs[i].Path == path {
			return &fs[i]
		}
	}
	return nil
}

func TestDetectOffersDevcontainerWhenTracked(t *testing.T) {
	d := dcRepo(t)
	if err := os.MkdirAll(filepath.Join(d, ".devcontainer"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, ".devcontainer", "devcontainer.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, ".devcontainer.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g := func(a ...string) {
		out, err := exec.Command("git", append([]string{"-C", d, "-c", "user.name=t", "-c", "user.email=t@t"}, a...)...).CombinedOutput()
		if err != nil {
			t.Fatal(string(out))
		}
	}
	g("add", ".")
	g("commit", "-q", "-m", "x")
	fs := Detect(d)
	for _, p := range []string{".devcontainer", ".devcontainer.json"} {
		f := dcFind(fs, p)
		if f == nil || f.State != Tracked || f.Tool != DevcontainerTool || !strings.Contains(f.Action, "adapters apply --tool devcontainer") {
			t.Fatalf("%s: %+v", p, f)
		}
	}
	if st := exec.Command("git", "-C", d, "status", "--porcelain"); true {
		out, _ := st.Output()
		if len(out) != 0 {
			t.Fatalf("tree changed: %s", out)
		}
	}
}

func TestDetectSkipsUntrackedDevcontainer(t *testing.T) {
	d := dcRepo(t)
	if err := os.MkdirAll(filepath.Join(d, ".devcontainer"), 0o755); err != nil {
		t.Fatal(err)
	}
	if f := dcFind(Detect(d), ".devcontainer"); f != nil {
		t.Fatalf("offered an untracked folder: %+v", f)
	}
}
