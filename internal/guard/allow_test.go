package guard_test

import (
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
)

func TestStripAllowedNeedsAReasonAndKeepsLineNumbers(t *testing.T) {
	f := guard.File{
		Path:  "a.md",
		Added: "keep one\nquote <!-- gi:allow cited in the changelog -->\nbare <!-- gi:allow -->\nkeep two\n",
		Lines: []int{10, 11, 12, 13},
	}
	files, allowed := guard.StripAllowed([]guard.File{f}, 0)
	if len(allowed) != 1 || allowed[0].Line != 11 || allowed[0].Reason != "cited in the changelog" {
		t.Fatalf("allowed %+v", allowed)
	}
	got := files[0]
	if got.Added != "keep one\nbare <!-- gi:allow -->\nkeep two\n" {
		t.Fatalf("added %q", got.Added)
	}
	if len(got.Lines) != 3 || got.Lines[1] != 12 || got.Lines[2] != 13 {
		t.Fatalf("lines %v", got.Lines)
	}
	if f.Added == got.Added {
		t.Fatal("input must not change")
	}
}

func TestStripAllowedStopsAtTheCap(t *testing.T) {
	t.Setenv(guard.EnvAllowMax, "2")
	f := guard.File{Path: "a", Added: "a gi:allow r\nb gi:allow r\nc gi:allow r\n", Lines: []int{1, 2, 3}}
	_, allowed := guard.StripAllowed([]guard.File{f}, 0)
	if len(allowed) != 2 {
		t.Fatalf("want 2, got %d", len(allowed))
	}
}

func TestAllowCapHoldsAcrossTheCommitsOfAScan(t *testing.T) {
	t.Setenv(guard.EnvAllowMax, "2")
	sc := &guard.Scanner{}
	f := guard.File{Path: "a", Added: "a gi:allow r\nb gi:allow r\n", Lines: []int{1, 2}}
	sc.Added([]guard.File{f}, "c1")
	sc.Added([]guard.File{f}, "c2")
	if len(sc.Allowed) != 2 {
		t.Fatalf("the cap is per scan, so the second commit honours none: got %d", len(sc.Allowed))
	}
}
