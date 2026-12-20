package adapter

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestExcludeLinesUseForwardSlashes(t *testing.T) {
	items := []Item{
		{Path: filepath.ToSlash(filepath.Join(".continue", "rules", "a.md"))},
		{Path: ".devcontainer/mine", Kind: "link"},
		{Path: "CLAUDE.md", block: true},
		{Path: "skipped.md", Action: Conflict},
	}
	want := []string{"/.continue/rules/a.md", "/.devcontainer/mine"}
	if got := excludeLines(items); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestApplyLinkFailureIsTyped(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "x"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	it := Item{Adapter: "t", Path: "x", Kind: "link", Action: Create, link: "y"}
	err := Apply(Project{Root: root}, []Item{it}, &Manifest{})
	var le *LinkError
	if !errors.As(err, &le) || le.Path != "x" {
		t.Fatalf("want LinkError for x, got %v", err)
	}
}
