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
	if len(hooks) != 2 {
		t.Fatalf("want 2 hooks, got %d", len(hooks))
	}
	_, _, proj := linked(t)
	for _, h := range hooks {
		fields := strings.Fields(h.Entry)
		if h.ID == "" || h.Name == "" || h.Language != "system" || h.PassFilenames || len(fields) < 2 || fields[0] != "git-incognito" {
			t.Fatalf("bad hook: %+v", h)
		}
		if len(h.Stages) != 1 || h.Stages[0] != "pre-commit" {
			t.Fatalf("%s: stages %v", h.ID, h.Stages)
		}
		if code, out := run(t, proj, append(fields[1:], "--json")...); code != 0 {
			t.Fatalf("%s: %q exit %d: %s", h.ID, h.Entry, code, out)
		}
	}
}
