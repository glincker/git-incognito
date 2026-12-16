package guard_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
)

func prose(seed string, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%s step %d: rotate the credentials for service-%d once the audit window closes on day %d\n", seed, i, i*7%13, i*3)
	}
	return b.String()
}

func TestChunksResyncAfterEdit(t *testing.T) {
	p := guard.ParamsFromEnv()
	orig := prose("alpha", 80)
	edited := strings.Replace(orig, "alpha step 20:", "alpha step twenty, edited:", 1)
	set := map[uint64]bool{}
	for _, h := range guard.Chunks(p, []byte(orig)) {
		set[h] = true
	}
	cs := guard.Chunks(p, []byte(edited))
	same := 0
	for _, h := range cs {
		if set[h] {
			same++
		}
	}
	if len(cs) < 8 || same*100/len(cs) < 70 {
		t.Fatalf("an edit should leave most chunks intact: %d of %d", same, len(cs))
	}
}

func TestChunksIgnoreCRLFAndShortTails(t *testing.T) {
	p := guard.ParamsFromEnv()
	a := guard.Chunks(p, []byte(prose("beta", 30)))
	b := guard.Chunks(p, []byte(strings.ReplaceAll(prose("beta", 30), "\n", "\r\n")))
	if fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatal("CRLF copy must chunk the same")
	}
	if len(guard.Chunks(p, []byte("tiny"))) != 0 {
		t.Fatal("chunks below the minimum length are skipped")
	}
}

func TestBuildDropsBoilerplateSharedByFiles(t *testing.T) {
	dir := t.TempDir()
	shared := prose("shared", 20)
	_ = os.WriteFile(filepath.Join(dir, "a.md"), []byte(shared+prose("only-a", 20)), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "b.md"), []byte(shared+prose("only-b", 20)), 0o644)
	ix := guard.Build(dir, guard.ParamsFromEnv())
	sc := &guard.Scanner{Idx: ix, Th: guard.Thresholds{MinMatches: 1, MinPercent: 1}}
	if got := sc.Added([]guard.File{{Path: "x", Added: shared}}, ""); len(got) != 0 {
		t.Fatalf("shared chunks must not be indexed: %v", got)
	}
	if got := sc.Added([]guard.File{{Path: "x", Added: prose("only-a", 20)}}, ""); len(got) == 0 {
		t.Fatal("unique chunks must be indexed")
	}
}

func TestGlobMatching(t *testing.T) {
	sc := &guard.Scanner{Block: []string{"plans/**", "*.secret", "**/draft.md", "docs/private/"}}
	cases := map[string]bool{
		"plans/a/b.md": true, "x/y.secret": true, "a/b/draft.md": true, "draft.md": true,
		"docs/private/x": true, "docs/public/x": false, "CLAUDE.md": false, "AGENTS.md": false,
	}
	for p, want := range cases {
		if got := len(sc.Paths([]string{p}, "")) > 0; got != want {
			t.Errorf("%s: got %v want %v", p, got, want)
		}
	}
	if len(sc.Paths([]string{"pkg/.incognito/n.md"}, "")) == 0 {
		t.Error("any .incognito component is blocked")
	}
}
