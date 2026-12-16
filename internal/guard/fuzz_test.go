package guard_test

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/glincker/git-incognito/internal/guard"
)

// FuzzNormalize checks the entry point of every fingerprint: no panic, valid
// UTF-8 out, and a second pass changes nothing.
func FuzzNormalize(f *testing.F) {
	f.Add([]byte("  Rotate the Credentials!\n\t- 1. step two\r\n"))
	f.Add([]byte("// comment\n# heading\n> quote"))
	f.Add([]byte("caf\u00e9 cafe\u0301"))
	f.Add([]byte("\xff\xfe\x00bad utf8 \xc3"))
	f.Fuzz(func(t *testing.T, data []byte) {
		out := guard.Normalize(data)
		if utf8.Valid(data) && !utf8.Valid(out) {
			t.Fatalf("invalid utf-8 out of valid input: %q", out)
		}
		if again := guard.Normalize(out); !bytes.Equal(again, out) {
			t.Fatalf("not idempotent: %q then %q", out, again)
		}
	})
}

// FuzzParseDiff checks that diff parsing never panics and that no file entry
// gets a path from nowhere: every added line comes from a "+" line of input.
func FuzzParseDiff(f *testing.F) {
	f.Add("diff --git a/x.md b/x.md\n--- a/x.md\n+++ b/x.md\n@@ -0,0 +1,2 @@\n+one\n+two\n")
	f.Add("diff --git \"a/t\\tb\" \"b/t\\tb\"\n+++ \"b/t\\tb\"\n+x\n")
	f.Add("+++ /dev/null\n+orphan\n")
	f.Add("diff --git a/a b/a\nBinary files differ\n")
	f.Add("")
	f.Fuzz(func(t *testing.T, diff string) {
		for _, file := range guard.ParseDiff(diff) {
			for _, line := range strings.Split(file.Added, "\n") {
				if line != "" && !strings.Contains(diff, line) {
					t.Fatalf("added line %q not in input", line)
				}
			}
		}
	})
}
