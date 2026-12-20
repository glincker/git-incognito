package guard

import (
	"fmt"
	"path"
	"strings"
)

// ReportSchema is the version of the JSON report printed by `guard check`.
const ReportSchema = 1

// Finding kinds.
const (
	KindNotesPath   = "notes-path"
	KindBlockedPath = "blocked-path"
	KindManagedPath = "managed-path"
	KindFingerprint = "fingerprint"
	KindWord        = "block-word"
)

type Finding struct {
	Kind   string `json:"kind"`
	Path   string `json:"path,omitempty"`
	Ref    string `json:"ref,omitempty"`
	Detail string `json:"detail"`
	// ID is stable across line moves, so a baseline can name the finding.
	ID string `json:"id,omitempty"`
	// Lines are the added line ranges that matched, in the changed file.
	Lines []LineRange `json:"lines,omitempty"`
}

type Report struct {
	Schema   int       `json:"schema"`
	OK       bool      `json:"ok"`
	Mode     string    `json:"mode"`
	Index    string    `json:"index"`
	Findings []Finding `json:"findings"`
	// Suppressed counts findings hidden by the baseline.
	Suppressed int `json:"suppressed,omitempty"`
	// Allowed lists the inline allow markers that were honoured.
	Allowed []Allowed `json:"allowed,omitempty"`
}

// Scanner applies the rules of one project. Idx may be nil, then only path
// rules and block words run.
type Scanner struct {
	Idx     *Index
	Th      Thresholds
	Block   []string
	Words   []string
	Managed []string
	// Allowed collects the inline allow markers honoured by Added.
	Allowed []Allowed
	// Locate adds matched line ranges to fingerprint findings. It costs a
	// search per flagged file, so only reports that print them turn it on.
	Locate bool
}

// File is the text a diff adds to one path.
type File struct {
	Path  string
	Added string
	// Lines holds the line number in the changed file of each added line,
	// parallel to the lines of Added. Empty when unknown.
	Lines []int
}

func matchGlob(pat, p string) bool {
	pat = strings.TrimPrefix(pat, "./")
	if rest, ok := strings.CutPrefix(pat, "**/"); ok {
		for i := 0; ; {
			if matchGlob(rest, p[i:]) {
				return true
			}
			j := strings.IndexByte(p[i:], '/')
			if j < 0 {
				return false
			}
			i += j + 1
		}
	}
	if dir, ok := strings.CutSuffix(pat, "/**"); ok {
		return p == dir || strings.HasPrefix(p, dir+"/")
	}
	if dir, ok := strings.CutSuffix(pat, "/"); ok {
		return p == dir || strings.HasPrefix(p, dir+"/")
	}
	if ok, _ := path.Match(pat, p); ok {
		return true
	}
	if !strings.Contains(pat, "/") {
		ok, _ := path.Match(pat, path.Base(p))
		return ok
	}
	return false
}

func inNotesDir(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part == ".incognito" {
			return true
		}
	}
	return false
}

// Paths applies stage one. The notes folder is always blocked; CLAUDE.md and
// AGENTS.md are blocked only if the user lists them.
func (s *Scanner) Paths(paths []string, ref string) []Finding {
	var out []Finding
	for _, p := range paths {
		switch {
		case inNotesDir(p):
			out = append(out, Finding{Kind: KindNotesPath, Path: p, Ref: ref, Detail: "path is under the private notes folder"})
			continue
		}
		managed := false
		for _, g := range s.Managed {
			if matchGlob(g, p) {
				managed = true
				out = append(out, Finding{Kind: KindManagedPath, Path: p, Ref: ref, Detail: "path is a managed link target"})
			}
		}
		if !managed && IsLocalOnly(p) {
			out = append(out, Finding{Kind: KindLocalSettings, Path: p, Ref: ref,
				Detail: "per-machine agent file, it often holds secrets: unstage it, or accept it with guard baseline"})
		}
		for _, g := range s.Block {
			if matchGlob(g, p) {
				out = append(out, Finding{Kind: KindBlockedPath, Path: p, Ref: ref, Detail: "path matches guard.block entry " + g})
				break
			}
		}
	}
	return out
}

func (s *Scanner) words(text, p, ref, where string) []Finding {
	var out []Finding
	low := strings.ToLower(text)
	for _, w := range s.Words {
		if w != "" && strings.Contains(low, strings.ToLower(w)) {
			out = append(out, Finding{Kind: KindWord, Path: p, Ref: ref, Detail: fmt.Sprintf("block word %q in %s", w, where)})
		}
	}
	return out
}

func (s *Scanner) match(text string) (matched, total int) {
	hits, total := s.matchTags(text)
	return len(hits), total
}

// matchTags returns the tags of text that are in the index and the tag count.
func (s *Scanner) matchTags(text string) (hits []uint64, total int) {
	if s.Idx == nil {
		return nil, 0
	}
	cs := s.Idx.Tags([]byte(text))
	for _, h := range cs {
		if s.Idx.has(h) {
			hits = append(hits, h)
		}
	}
	return hits, len(cs)
}

func (s *Scanner) over(matched, total int) bool {
	if matched == 0 || total == 0 {
		return false
	}
	return matched >= s.Th.MinMatches || matched*100/total >= s.Th.MinPercent
}

// Added scans the added lines of each file, then the sum over the whole diff.
func (s *Scanner) Added(files []File, ref string) []Finding {
	files, allowed := StripAllowed(files, len(s.Allowed))
	s.Allowed = append(s.Allowed, allowed...)
	var out []Finding
	sumM, flagged := 0, false
	var allHits []uint64
	for _, f := range files {
		hits, n := s.matchTags(f.Added)
		m := len(hits)
		sumM += m
		allHits = append(allHits, hits...)
		if s.over(m, n) {
			flagged = true
			var lines []LineRange
			if s.Locate {
				lines = s.spans(f)
			}
			out = append(out, Finding{Kind: KindFingerprint, Path: f.Path, Ref: ref, Detail: fmt.Sprintf("%d of %d chunks match private notes", m, n), ID: tagID(KindFingerprint, f.Path, hits), Lines: lines})
		}
		out = append(out, s.words(f.Added, f.Path, ref, "added lines")...)
	}
	if !flagged && sumM >= s.Th.MinMatches && sumM > 0 {
		out = append(out, Finding{Kind: KindFingerprint, Ref: ref, Detail: fmt.Sprintf("%d chunks across the added lines match private notes", sumM), ID: tagID(KindFingerprint, "", allHits)})
	}
	return out
}

// Message scans a commit message with the same rules.
func (s *Scanner) Message(msg, ref string) []Finding {
	var out []Finding
	m, n := s.match(msg)
	if m > 0 && n > 0 && (m >= s.Th.MinMatches || m*100/n >= s.Th.MinPercent) {
		out = append(out, Finding{Kind: KindFingerprint, Ref: ref, Detail: fmt.Sprintf("commit message: %d of %d chunks match private notes", m, n)})
	}
	return append(out, s.words(msg, "", ref, "commit message")...)
}

// ParseDiff splits `git diff -U0` output into the added text per file.
func ParseDiff(diff string) []File {
	var files []File
	var cur *File
	var b strings.Builder
	inHunk := false
	next := 0
	flush := func() {
		if cur != nil {
			cur.Added = b.String()
			files = append(files, *cur)
		}
		cur = nil
		b.Reset()
	}
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
			cur, inHunk = &File{}, false
		case cur == nil:
		case !inHunk && strings.HasPrefix(line, "+++ "):
			p := strings.TrimRight(strings.TrimPrefix(line, "+++ "), "\t")
			cur.Path = strings.TrimPrefix(p, "b/")
			if p == "/dev/null" {
				cur.Path = ""
			}
		case strings.HasPrefix(line, "@@"):
			inHunk = true
			next = hunkStart(line)
		case inHunk && strings.HasPrefix(line, "+"):
			b.WriteString(line[1:])
			b.WriteByte('\n')
			cur.Lines = append(cur.Lines, next)
			next++
		case inHunk && strings.HasPrefix(line, " "):
			next++
		}
	}
	flush()
	out := files[:0]
	for _, f := range files {
		if f.Path != "" && f.Added != "" {
			out = append(out, f)
		}
	}
	return out
}

// hunkStart returns the first new-file line of a "@@ -a,b +c,d @@" header.
func hunkStart(h string) int {
	i := strings.Index(h, "+")
	if i < 0 {
		return 0
	}
	n := 0
	for _, r := range h[i+1:] {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}
