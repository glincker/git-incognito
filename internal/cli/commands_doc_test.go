package cli_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every command the binary registers must be named in docs/commands.md, so a
// new command cannot ship undocumented.
func TestEveryCommandIsInTheCommandReference(t *testing.T) {
	_, out := run(t, t.TempDir(), "no-such-command")
	m := regexp.MustCompile(`commands: \[([^\]]+)\]`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("usage text changed: %q", out)
	}
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "commands.md"))
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Fields(m[1])
	if len(names) < 20 {
		t.Fatalf("expected the full command list, got %v", names)
	}
	for _, n := range names {
		if !regexp.MustCompile("`" + regexp.QuoteMeta(n) + "[ `]").Match(doc) {
			t.Errorf("command %q is registered but missing from docs/commands.md", n)
		}
	}
}
