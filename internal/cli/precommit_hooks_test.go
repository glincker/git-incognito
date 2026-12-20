package cli_test

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type preCommitHook struct {
	ID            string   `yaml:"id"`
	Name          string   `yaml:"name"`
	Entry         string   `yaml:"entry"`
	Language      string   `yaml:"language"`
	PassFilenames bool     `yaml:"pass_filenames"`
	Stages        []string `yaml:"stages"`
}

// The hook ids in .pre-commit-hooks.yaml must run real commands.
func TestPreCommitHooksFileRunsRealCommands(t *testing.T) {
	raw, err := os.ReadFile("../../.pre-commit-hooks.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var hooks []preCommitHook
	if err := yaml.Unmarshal(raw, &hooks); err != nil {
		t.Fatal(err)
	}
	if len(hooks) != 3 {
		t.Fatalf("want 3 hooks, got %d", len(hooks))
	}
	_, _, proj := linked(t)
	for _, h := range hooks {
		if h.ID == "" || h.Name == "" || h.Language != "system" || h.PassFilenames || len(h.Stages) != 1 {
			t.Fatalf("bad hook: %+v", h)
		}
		if h.Stages[0] == "pre-push" {
			// The push entry is a shell wrapper: check the inner command and run it with a real range.
			if !strings.Contains(h.Entry, "git-incognito guard check --range") {
				t.Fatalf("%s: entry %q", h.ID, h.Entry)
			}
			if code, out := run(t, proj, "guard", "check", "--range", "HEAD..HEAD", "--json"); code != 0 {
				t.Fatalf("%s: exit %d: %s", h.ID, code, out)
			}
			continue
		}
		fields := strings.Fields(h.Entry)
		if len(fields) < 2 || fields[0] != "git-incognito" || h.Stages[0] != "pre-commit" {
			t.Fatalf("bad hook: %+v", h)
		}
		if code, out := run(t, proj, append(fields[1:], "--json")...); code != 0 {
			t.Fatalf("%s: %q exit %d: %s", h.ID, h.Entry, code, out)
		}
	}
}
