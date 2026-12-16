package guard_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/glincker/git-incognito/internal/guard"
)

func utf16Bytes(s string, big, bom bool) []byte {
	var out []byte
	put := func(u uint16) {
		if big {
			out = append(out, byte(u>>8), byte(u))
		} else {
			out = append(out, byte(u), byte(u>>8))
		}
	}
	if bom {
		put(0xFEFF)
	}
	for _, u := range utf16.Encode([]rune(s)) {
		put(u)
	}
	return out
}

func TestNormalizeEquivalentForms(t *testing.T) {
	const plain = "the cafe resume plan is to rotate the credential"
	pairs := []struct{ name, a, b string }{
		{"nfc vs nfd", "café résumé plan", "cafe\u0301 re\u0301sume\u0301 plan"},
		{"ligature", "of\ufb01ce \ufb02ow", "office flow"},
		{"superscript", "x\u00b2 plus y", "x2 plus y"},
		{"bidi controls", "ro\u202etate\u202c the \u2066keys\u2069", "rotate the keys"},
		{"lrm rlm", "a\u200eb\u200f c", "ab c"},
		{"variation selector", "key\ufe0f ring", "key ring"},
		{"smart quotes", "\u201csecret\u201d \u2018plan\u2019", "\"secret\" 'plan'"},
		{"dash variants", "rate\u2011limit \u2013 design \u2014 notes", "rate-limit - design - notes"},
		{"minus sign", "a\u2212b", "a-b"},
		{"exotic spaces", "a\u00a0b\u2003c\u202fd\u3000e", "a b c d e"},
		{"cr only", "one\rtwo\rthree", "one two three"},
		{"cr list numbers", "1. one\r2. two", "one two"},
		{"line separator", "one\u2028two\u2029three", "one two three"},
		{"utf8 bom", "\ufeffrotate the keys", "rotate the keys"},
		{"utf16 le bom", string(utf16Bytes("Rotate the keys", false, true)), "rotate the keys"},
		{"utf16 be bom", string(utf16Bytes("Rotate the keys", true, true)), "rotate the keys"},
		{"utf16 le no bom", string(utf16Bytes("Rotate the keys", false, false)), "rotate the keys"},
		{"utf16 be no bom", string(utf16Bytes("Rotate the keys", true, false)), "rotate the keys"},
		{"mixed", "Résumé\u00a0\u201cPlan\u201d\r\n", "re\u0301sume\u0301 plan"},
	}
	for _, c := range pairs {
		a, b := guard.Normalize([]byte(c.a)), guard.Normalize([]byte(c.b))
		if string(a) != string(b) {
			t.Errorf("%s: %q != %q", c.name, a, b)
		}
	}
	if got := string(guard.Normalize([]byte(plain))); got != plain {
		t.Errorf("plain text changed: %q", got)
	}
}

func TestNormalizeKeepsDifferentWordsApart(t *testing.T) {
	pairs := []struct{ name, a, b string }{
		{"different words", "rotate the keys", "rotate the locks"},
		{"accent is a different word", "resume plan", "résumé plan"},
		{"digits", "version 12", "version 13"},
		{"cyrillic is not latin", "secret", "\u0455ecret"},
		{"word boundary", "ab cd", "abc d"},
		{"hyphen splits", "rate limit", "ratelimit"},
		{"utf16 no bom, other text", string(utf16Bytes("alpha beta", false, false)), "alpha gamma"},
	}
	for _, c := range pairs {
		if string(guard.Normalize([]byte(c.a))) == string(guard.Normalize([]byte(c.b))) {
			t.Errorf("%s: %q and %q collapsed", c.name, c.a, c.b)
		}
	}
}

func TestDecodeTextLeavesBinaryAlone(t *testing.T) {
	bin := []byte{0x7f, 'E', 'L', 'F', 0, 0, 0, 1, 0, 2, 0, 0, 0xde, 0xad, 0, 0, 0xbe, 0xef}
	if got := guard.DecodeText(bin); string(got) != string(bin) {
		t.Fatalf("binary data must be returned unchanged, got %x", got)
	}
	if got := guard.DecodeText([]byte("ab")); string(got) != "ab" {
		t.Fatalf("short ascii changed: %q", got)
	}
}

func TestUTF16NoteIsIndexedAndMatched(t *testing.T) {
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes")
	if err := os.MkdirAll(notes, 0o700); err != nil {
		t.Fatal(err)
	}
	text := notePassage(11, 40)
	if err := os.WriteFile(filepath.Join(notes, "export.txt"), utf16Bytes(text, false, true), 0o600); err != nil {
		t.Fatal(err)
	}
	idx := filepath.Join(dir, "guard", "p.json")
	ix, _, err := guard.Rebuild(idx, notes, false, false)
	if err != nil || ix.Len() == 0 {
		t.Fatalf("a UTF-16 note must be fingerprinted: err=%v", err)
	}
	have := map[uint64]bool{}
	for _, s := range ix.Hashes {
		v, _ := strconv.ParseUint(s, 16, 64)
		have[v] = true
	}
	hits := 0
	for _, tag := range ix.Tags([]byte(strings.ToUpper(text))) {
		if have[tag] {
			hits++
		}
	}
	if hits == 0 {
		t.Fatal("a UTF-8 copy of a UTF-16 note must match its index")
	}
}

func TestOldNormVersionIsStaleAndRebuilt(t *testing.T) {
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes")
	if err := os.MkdirAll(notes, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(notes, "a.md"), []byte(notePassage(5, 30)), 0o600); err != nil {
		t.Fatal(err)
	}
	idx := filepath.Join(dir, "guard", "p.json")
	if _, _, err := guard.Rebuild(idx, notes, false, false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(idx)
	old := strings.Replace(string(b), `"norm":2`, `"norm":1`, 1)
	if old == string(b) {
		t.Fatal("index must record the normalisation version")
	}
	if err := os.WriteFile(idx, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if guard.State(idx, notes) != guard.StateStale {
		t.Fatal("an index with an older normalisation must be stale")
	}
	ix, rebuilt, err := guard.Refresh(idx, notes)
	if err != nil || !rebuilt || ix.Params.Norm != guard.NormVersion {
		t.Fatalf("refresh must rebuild: err=%v rebuilt=%v", err, rebuilt)
	}
}

func FuzzNormalize(f *testing.F) {
	seeds := []string{"", "Rotate The KEYS", "café", "cafe\u0301", "\ufeffbom", "a\u200bb", "x\u202ey",
		"1. one\r2) two", "\xff\xfeh\x00i\x00", "\xfe\xff\x00h\x00i", "h\x00i\x00 \x00t\x00h\x00e\x00r\x00e\x00", "\xed\xa0\x80", "\ufb01\u00b2\uff21"}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		out := guard.Normalize(in)
		if !utf8.Valid(out) {
			t.Fatalf("invalid utf-8 for %q: %q", in, out)
		}
		if again := guard.Normalize(out); string(again) != string(out) {
			t.Fatalf("not idempotent for %q: %q then %q", in, out, again)
		}
	})
}

// An accented note must still match when pasted decomposed, with smart quotes
// and exotic spaces, or re-encoded as UTF-16.
func TestVariantCopiesMatchAccentedNote(t *testing.T) {
	p := guard.ParamsFromEnv()
	base := strings.ReplaceAll(notePassage(21, 40), "alpha", "café")
	base = strings.ReplaceAll(base, "bridge", "résumé")
	have := map[uint64]bool{}
	for _, h := range guard.Chunks(p, []byte(base)) {
		have[h] = true
	}
	decomposed := strings.NewReplacer("é", "e\u0301").Replace(base)
	variants := map[string]string{
		"nfd":      decomposed,
		"spaces":   strings.ReplaceAll(base, " ", "\u00a0"),
		"quotes":   strings.ReplaceAll(base, ".", "\u2019"),
		"utf16 le": string(utf16Bytes(base, false, true)),
		"utf16 be": string(utf16Bytes(base, true, false)),
	}
	for name, v := range variants {
		hits, all := 0, guard.Chunks(p, []byte(v))
		for _, h := range all {
			if have[h] {
				hits++
			}
		}
		if len(all) == 0 || hits*2 < len(all) {
			t.Errorf("%s: %d of %d chunks match", name, hits, len(all))
		}
	}
}
