package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The site serves llms.txt at its root. Every doc page must be listed there,
// so a model reading it can find a new page.
func TestLLMSIndexListsEveryDoc(t *testing.T) {
	root := filepath.Join("..", "..")
	idx, err := os.ReadFile(filepath.Join(root, "site", "llms.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, glob := range []string{"docs/*.md", "docs/guides/*.md"} {
		files, _ := filepath.Glob(filepath.Join(root, glob))
		for _, f := range files {
			rel, _ := filepath.Rel(filepath.Join(root, "docs"), f)
			rel = filepath.ToSlash(rel)
			if rel == "README.md" {
				continue
			}
			if !strings.Contains(string(idx), "/docs/"+rel+")") {
				t.Errorf("site/llms.txt does not list docs/%s", rel)
			}
		}
	}
	if hasDash(string(idx)) {
		t.Error("site/llms.txt has an em or en dash")
	}
}
