package guard

import (
	"strings"
	"testing"
)

func TestBuildFromTextMatches(t *testing.T) {
	var note string
	for i, l := range []string{
		"Launch plan for the unreleased gizmo, draft four, not for customers.",
		"The pricing tier is 41 dollars per seat, kept internal until the board signs off.",
		"Owner of the migration is the infra team, deadline is the third week of March.",
		"Risks: the vendor contract renews in May and the discount may not carry over.",
		"We agreed to tell partners only after the security review finishes next quarter.",
		"Budget for the second phase sits at roughly two hundred thousand, split across teams.",
		"Fallback plan if the launch slips: ship the CLI first and hold back the dashboard.",
		"Names on the early access list are stored in the private sheet, never in the repo.",
	} {
		note += l + " (" + strings.Repeat("x", i+1) + ")\n"
	}
	ix := BuildFromText(note, ParamsFromEnv())
	if ix.Len() == 0 {
		t.Fatal("empty index")
	}
	s := &Scanner{Idx: ix, Th: Thresholds{MinMatches: 1, MinPercent: 1}}
	if len(s.Text("hello "+note, TextKindText, "")) == 0 {
		t.Fatal("expected a match for pasted note")
	}
	if len(s.Text("a totally different sentence about weather and bread", TextKindText, "")) != 0 {
		t.Fatal("unexpected match")
	}
	if got := s.MatchLines("intro line\n"+note, 3); len(got) == 0 {
		t.Fatal("expected matching lines")
	}
}
