package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
	"gopkg.in/yaml.v3"
)

func snippet(t *testing.T, name string) string {
	t.Helper()
	testutil.Setup(t)
	code, out := run(t, t.TempDir(), "hooks", "snippet", name)
	if code != 0 {
		t.Fatal(out)
	}
	if hasDash(out) {
		t.Fatal("dash in snippet")
	}
	return out
}

func TestHooksSnippetYAML(t *testing.T) {
	for _, name := range []string{"lefthook", "pre-commit"} {
		out := snippet(t, name)
		var v map[string]any
		if err := yaml.Unmarshal([]byte(out), &v); err != nil {
			t.Fatalf("%s is not valid yaml: %v\n%s", name, err, out)
		}
		if !strings.Contains(out, "git-incognito guard check --staged") || !strings.Contains(out, "guard check --range") {
			t.Fatalf("%s misses a guard call:\n%s", name, out)
		}
	}
	var cfg struct {
		Repos []struct {
			Hooks []struct{ Entry, Language string }
		}
	}
	if err := yaml.Unmarshal([]byte(snippet(t, "pre-commit")), &cfg); err != nil || len(cfg.Repos) != 1 || len(cfg.Repos[0].Hooks) != 2 {
		t.Fatalf("pre-commit shape wrong: %v %+v", err, cfg)
	}
}

func TestHooksSnippetLefthookRunBlockIsShell(t *testing.T) {
	var cfg map[string]map[string]map[string]map[string]any
	if err := yaml.Unmarshal([]byte(snippet(t, "lefthook")), &cfg); err != nil {
		t.Fatal(err)
	}
	run, ok := cfg["pre-push"]["commands"]["incognito-guard"]["run"].(string)
	if !ok {
		t.Fatal("no pre-push run block")
	}
	shSyntax(t, run)
}

func TestHooksSnippetHuskyIsShell(t *testing.T) {
	out := snippet(t, "husky")
	parts := strings.Split(out, "# .husky/")[1:]
	if len(parts) != 2 {
		t.Fatalf("want two husky files:\n%s", out)
	}
	for _, part := range parts {
		_, body, _ := strings.Cut(part, "\n")
		shSyntax(t, body)
	}
}

func shSyntax(t *testing.T, script string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "s.sh")
	if err := os.WriteFile(f, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("sh", "-n", f).CombinedOutput(); err != nil {
		t.Fatalf("sh -n failed: %v %s\n%s", err, out, script)
	}
}

func TestHooksSnippetRejectsUnknown(t *testing.T) {
	testutil.Setup(t)
	if code, _ := run(t, t.TempDir(), "hooks", "snippet", "nope"); code == 0 {
		t.Fatal("unknown manager accepted")
	}
	if code, _ := run(t, t.TempDir(), "hooks", "snippet"); code == 0 {
		t.Fatal("missing manager accepted")
	}
}
