package guard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func winnowWords(seed, n int) string {
	var b strings.Builder
	x := uint32(seed)*2654435761 + 1
	for i := 0; i < n; i++ {
		x = x*1664525 + 1013904223
		b.WriteString("w")
		b.WriteString(strings.Repeat(string(rune('a'+x>>24%26)), 1+int(x>>16%4)))
		b.WriteString(" ")
	}
	return b.String()
}

func TestWinnowSharedPassageSharesTag(t *testing.T) {
	p := Params{Win: 16, WinK: 24}
	shared := winnowWords(1, 40)
	a := winnowTags(p, nil, Normalize([]byte(winnowWords(2, 50)+shared+winnowWords(3, 50))))
	b := winnowTags(p, nil, Normalize([]byte(winnowWords(4, 30)+shared+winnowWords(5, 30))))
	set := map[uint64]bool{}
	for _, h := range a {
		set[h] = true
	}
	n := 0
	for _, h := range b {
		if set[h] {
			n++
		}
	}
	if n == 0 {
		t.Fatal("a shared passage longer than window+k produced no common tag")
	}
}

func TestWinnowKeyedDiffersFromUnkeyed(t *testing.T) {
	p := Params{Win: 8, WinK: 16}
	data := Normalize([]byte(winnowWords(7, 60)))
	u := winnowTags(p, nil, data)
	k := winnowTags(p, []byte("0123456789abcdef0123456789abcdef"), data)
	if len(u) == 0 || len(u) != len(k) || u[0] == k[0] {
		t.Fatalf("unkeyed %d keyed %d tags, first equal %v", len(u), len(k), len(u) > 0 && len(k) > 0 && u[0] == k[0])
	}
}

func TestWinnowShortTextAndOff(t *testing.T) {
	p := Params{Win: 8, WinK: 16}
	if got := winnowTags(p, nil, []byte("short")); got != nil {
		t.Fatalf("short text gave %d tags", len(got))
	}
	if got := winnowTags(Params{}, nil, []byte(winnowWords(1, 30))); got != nil {
		t.Fatalf("off gave %d tags", len(got))
	}
}

func TestWinnowIndexWithoutPassIsStaleAndRebuilt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	notes, state := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(notes, "a.md"), []byte(winnowWords(9, 200)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvWinnowWindow, "0")
	path := filepath.Join(state, "ix.json")
	if _, _, err := Refresh(path, notes); err != nil {
		t.Fatal(err)
	}
	if State(path, notes) != StateFresh {
		t.Fatal("index built without winnow should be fresh while winnow is off")
	}
	t.Setenv(EnvWinnowWindow, "")
	if State(path, notes) != StateStale {
		t.Fatal("turning winnow on must mark the old index stale")
	}
	ix, wrote, err := Refresh(path, notes)
	if err != nil || !wrote || ix.Params.Winnow != WinnowVersion {
		t.Fatalf("refresh wrote=%v winnow=%d err=%v", wrote, ix.Params.Winnow, err)
	}
	if State(path, notes) != StateFresh {
		t.Fatal("rebuilt index should be fresh")
	}
}

func TestWinnowCatchesShortExcerptChunksMiss(t *testing.T) {
	notes := t.TempDir()
	note := winnowWords(11, 400)
	if err := os.WriteFile(filepath.Join(notes, "a.md"), []byte(note), 0o600); err != nil {
		t.Fatal(err)
	}
	p := ParamsFromEnv()
	ix := Build(notes, p)
	sc := &Scanner{Idx: ix, Th: Thresholds{MinMatches: 2, MinPercent: 50}}
	words := strings.Fields(note)
	excerpt := strings.Join(words[100:140], " ") + " and then some unrelated closing words about nothing"
	if f := sc.Added([]File{{Path: "x.txt", Added: excerpt}}, ""); len(f) == 0 {
		t.Fatal("a 40 word excerpt was not caught")
	}
}
