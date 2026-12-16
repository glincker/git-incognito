package wizard

import "testing"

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
