package guard

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// Text kinds accepted by `guard check --stdin`.
const (
	TextKindText      = "text"
	TextKindCommitMsg = "commit-msg"
	TextKindPRBody    = "pr-body"
	TextKindCommand   = "command"
)

// EnvStdinMaxKB caps the text read from stdin; DefStdinMaxKB is its default.
const (
	EnvStdinMaxKB = "GITINCOGNITO_GUARD_STDIN_MAX_KB"
	DefStdinMaxKB = 256
)

// ValidTextKind reports whether k is a known --kind value.
func ValidTextKind(k string) bool {
	switch k {
	case TextKindText, TextKindCommitMsg, TextKindPRBody, TextKindCommand:
		return true
	}
	return false
}

// StdinMaxBytes is the size cap for stdin text, from the environment.
func StdinMaxBytes() int { return envInt(EnvStdinMaxKB, DefStdinMaxKB) * 1024 }

// Text scans arbitrary outgoing text with the content rules only: block words
// and chunk fingerprints. A word is never echoed back, so a finding is safe to
// show to an agent. notesDir, when set, lets a fingerprint finding name the
// matching note files in Path (one finding per note, never their text).
func (s *Scanner) Text(text, kind, notesDir string) []Finding {
	var out []Finding
	m, n := s.match(text)
	if s.over(m, n) {
		detail := fmt.Sprintf("%d of %d chunks match private notes", m, n)
		var notes []string
		if notesDir != "" {
			notes = s.Idx.MatchingNotes(notesDir, text)
		}
		for _, p := range notes {
			out = append(out, Finding{Kind: KindFingerprint, Path: p, Ref: kind, Detail: detail})
		}
		if len(notes) == 0 {
			out = append(out, Finding{Kind: KindFingerprint, Ref: kind, Detail: detail})
		}
	}
	low := strings.ToLower(text)
	for _, w := range s.Words {
		if w != "" && strings.Contains(low, strings.ToLower(w)) {
			out = append(out, Finding{Kind: KindWord, Ref: kind, Detail: "a configured block word appears in the text"})
			break
		}
	}
	return out
}

// MatchingNotes lists the note files (relative paths) that share a chunk with
// text. The index stores no paths, so the notes are read again, locally.
func (ix *Index) MatchingNotes(notesDir, text string) []string {
	want := map[uint64]bool{}
	for _, h := range ix.Tags([]byte(text)) {
		if ix.has(h) {
			want[h] = true
		}
	}
	var out []string
	for _, f := range listNotes(notesDir, ix.Params) {
		b, err := os.ReadFile(f.path)
		if err != nil || looksBinary(b) {
			continue
		}
		for _, h := range ix.Tags(b) {
			if want[h] {
				out = append(out, f.rel)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}
