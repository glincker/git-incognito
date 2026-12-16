package guard_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
)

func TestNormalizeTable(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"case", "Rotate The KEYS", "rotate the keys"},
		{"whitespace", "a \t b\n\n\n  c", "a b c"},
		{"crlf", "one\r\ntwo\r\n", "one two"},
		{"line comments", "// first\n# second\n-- third", "first second third"},
		{"block comment", "/* alpha\n * beta\n */", "alpha beta"},
		{"quote and bullets", "> - \u201cquoted\u201d \u2022 item", "quoted item"},
		{"list number", "1. one\n12) two\n3. three", "one two three"},
		{"zero width", "se\u200bcr\u2060et\uFEFF", "secret"},
		{"fullwidth and nbsp", "\uff21\uff22\uff23\u00a0x", "abc x"},
		{"curly apostrophe", "don\u2019t", "don t"},
		{"empty", " \n\t", ""},
	}
	for _, c := range cases {
		if got := string(guard.Normalize([]byte(c.in))); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

var vocab = strings.Fields("alpha bridge cinder delta ember fjord garnet harbor iris jasper kelp lumen maple nectar onyx pylon quartz raven saffron tundra umber velvet willow xenon yarrow zephyr audit rotate credential window ledger proxy shard quorum lease token")

// notePassage makes varied, deterministic text of about n lines.
func notePassage(seed uint64, n int) string {
	r := rand.New(rand.NewPCG(seed, 99))
	var b strings.Builder
	for i := 0; i < n; i++ {
		k := 8 + r.IntN(8)
		for j := 0; j < k; j++ {
			b.WriteString(vocab[r.IntN(len(vocab))])
			if r.IntN(9) == 0 {
				fmt.Fprintf(&b, "%d", r.IntN(900))
			}
			b.WriteByte(' ')
		}
		b.WriteString("\n")
	}
	return b.String()
}

func scannerFor(t *testing.T, notes ...string) *guard.Scanner {
	t.Helper()
	dir := t.TempDir()
	for i, n := range notes {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("n%d.md", i)), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return &guard.Scanner{Idx: guard.Build(dir, guard.ParamsFromEnv()), Th: guard.ThresholdsFromEnv()}
}

func flagged(sc *guard.Scanner, text string) bool {
	return len(sc.Added([]guard.File{{Path: "a.go", Added: text}}, "t")) > 0
}

func TestReshapedCopiesAreDetected(t *testing.T) {
	note := notePassage(1, 40)
	sc := scannerFor(t, note, notePassage(2, 40))
	lines := strings.Split(strings.TrimSpace(note), "\n")
	wrap := func(prefix string) string {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = prefix + l
		}
		return strings.Join(out, "\n")
	}
	transforms := map[string]string{
		"verbatim":    note,
		"lower":       strings.ToLower(note),
		"upper":       strings.ToUpper(note),
		"slashes":     wrap("// "),
		"hash":        wrap("# "),
		"quote":       wrap("> "),
		"bullets":     wrap("- "),
		"whitespace":  strings.ReplaceAll(note, " ", "  "),
		"crlf":        strings.ReplaceAll(note, "\n", "\r\n"),
		"reflow":      strings.ReplaceAll(note, "\n", " "),
		"excerpt":     strings.Join(lines[10:22], "\n"),
		"zero width":  strings.ReplaceAll(note, "e", "e\u200b"),
		"block start": "/*\n" + wrap(" * ") + "\n */",
	}
	for name, text := range transforms {
		if !flagged(sc, text) {
			t.Errorf("%s copy of a note was not detected", name)
		}
	}
}

func TestUnrelatedTextIsNotFlagged(t *testing.T) {
	sc := scannerFor(t, notePassage(1, 40), notePassage(2, 40))
	// Same vocabulary and shape, different draws: shared words must not count.
	for seed := uint64(100); seed < 140; seed++ {
		if flagged(sc, notePassage(seed, 30)) {
			t.Fatalf("unrelated text with seed %d was flagged", seed)
		}
	}
}

func TestOldIndexVersionRebuildsTransparently(t *testing.T) {
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes")
	if err := os.MkdirAll(notes, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(notes, "p.md"), []byte(notePassage(3, 40)), 0o644); err != nil {
		t.Fatal(err)
	}
	idx := filepath.Join(dir, "guard", "demo.json")
	if _, _, err := guard.Rebuild(idx, notes, false, false); err != nil {
		t.Fatal(err)
	}
	if guard.State(idx, notes) != guard.StateFresh {
		t.Fatal("a new index must be fresh")
	}
	// An index written before versioning has no version field.
	b, _ := os.ReadFile(idx)
	old := strings.Replace(string(b), fmt.Sprintf(`"version":%d,`, guard.IndexVersion), "", 1)
	if old == string(b) {
		t.Fatal("index must carry a version field")
	}
	if err := os.WriteFile(idx, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if ix, _ := guard.LoadIndex(idx); ix != nil {
		t.Fatal("an index of another version must not load")
	}
	if guard.State(idx, notes) != guard.StateStale {
		t.Fatal("an old index must report stale, not missing")
	}
	ix, rebuilt, err := guard.Refresh(idx, notes)
	if err != nil || !rebuilt || ix == nil {
		t.Fatalf("refresh must rebuild: err=%v rebuilt=%v", err, rebuilt)
	}
	if guard.State(idx, notes) != guard.StateFresh {
		t.Fatal("after refresh the index must be fresh")
	}
}

func TestNormalizeOffKeepsRawBehaviour(t *testing.T) {
	t.Setenv(guard.EnvNormalize, "0")
	t.Setenv(guard.EnvChunkAvg2, "0")
	note := notePassage(4, 40)
	sc := scannerFor(t, note)
	if !flagged(sc, note) || flagged(sc, strings.ToUpper(note)) {
		t.Fatal("with normalisation off only the exact text matches")
	}
}
