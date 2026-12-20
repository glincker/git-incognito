package guard_test

import (
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
)

func TestPathsBlockLocalOnlyFiles(t *testing.T) {
	sc := &guard.Scanner{}
	for _, p := range []string{".claude/settings.local.json", "pkg/api/.claude/settings.local.json", "pkg/CLAUDE.local.md"} {
		got := sc.Paths([]string{p}, "")
		if len(got) != 1 || got[0].Kind != guard.KindLocalSettings {
			t.Fatalf("%s: want one local-settings finding, got %+v", p, got)
		}
	}
	for _, p := range []string{".claude/settings.json", "docs/settings.local.json", "x.claude/settings.local.json"} {
		if got := sc.Paths([]string{p}, ""); len(got) != 0 {
			t.Fatalf("%s must pass, got %+v", p, got)
		}
	}
}

func TestManagedPointerIsNotReportedTwice(t *testing.T) {
	sc := &guard.Scanner{Managed: []string{"CLAUDE.local.md"}}
	if got := sc.Paths([]string{"CLAUDE.local.md"}, ""); len(got) != 1 || got[0].Kind != guard.KindManagedPath {
		t.Fatalf("got %+v", got)
	}
}
