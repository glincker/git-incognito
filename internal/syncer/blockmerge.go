package syncer

import (
	"regexp"
	"strings"
)

var headingRe = regexp.MustCompile(`^#{1,6}(\s|$)`)

// tokenize splits text into heading lines, paragraph blocks and blank runs.
// Joining the tokens gives back the exact input, so a merge never reformats.
func tokenize(s string) []string {
	var toks []string
	var cur strings.Builder
	curBlank, inFence := false, false
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for _, line := range strings.SplitAfter(s, "\n") {
		if line == "" {
			continue
		}
		trimmed := strings.TrimSpace(line)
		blank := !inFence && trimmed == ""
		if blank != curBlank {
			flush()
			curBlank = blank
		}
		if !blank && !inFence && headingRe.MatchString(line) {
			flush()
			cur.WriteString(line)
			flush()
			continue
		}
		cur.WriteString(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
		}
	}
	flush()
	return toks
}

type hunk struct {
	b0, b1 int
	repl   []string
}

// diffHunks returns the spans of base that other replaces, via an LCS table.
func diffHunks(base, other []string) []hunk {
	pre := 0
	for pre < len(base) && pre < len(other) && base[pre] == other[pre] {
		pre++
	}
	suf := 0
	for suf < len(base)-pre && suf < len(other)-pre && base[len(base)-1-suf] == other[len(other)-1-suf] {
		suf++
	}
	a, b := base[pre:len(base)-suf], other[pre:len(other)-suf]
	n, m := len(a), len(b)
	w := m + 1
	dp := make([]int32, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i*w+j] = dp[(i+1)*w+j+1] + 1
			} else if dp[(i+1)*w+j] >= dp[i*w+j+1] {
				dp[i*w+j] = dp[(i+1)*w+j]
			} else {
				dp[i*w+j] = dp[i*w+j+1]
			}
		}
	}
	var hs []hunk
	i, j := 0, 0
	for i < n || j < m {
		if i < n && j < m && a[i] == b[j] {
			i++
			j++
			continue
		}
		si, sj := i, j
		for i < n || j < m {
			if i < n && j < m && a[i] == b[j] {
				break
			}
			if j >= m || (i < n && dp[(i+1)*w+j] >= dp[i*w+j+1]) {
				i++
			} else {
				j++
			}
		}
		hs = append(hs, hunk{pre + si, pre + i, b[sj:j]})
	}
	return hs
}

func applyHunks(base []string, s, e int, hs []hunk) []string {
	var out []string
	p := s
	for _, h := range hs {
		out = append(out, base[p:h.b0]...)
		out = append(out, h.repl...)
		p = h.b1
	}
	return append(out, base[p:e]...)
}

func sameToks(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func withNL(toks []string) string {
	s := strings.Join(toks, "")
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s
}

const (
	markLocal  = "<<<<<<< local"
	markSplit  = "======="
	markRemote = ">>>>>>> remote"
)

// mergeBlocks is a three-way merge over blocks. Edits to different blocks
// combine. Edits that touch the same block become a conflict region that
// keeps both versions between markers.
func mergeBlocks(base, ours, theirs string) (string, int) {
	b, o, t := tokenize(base), tokenize(ours), tokenize(theirs)
	ha, hb := diffHunks(b, o), diffHunks(b, t)
	var out []string
	conflicts, ia, ib, pos := 0, 0, 0, 0
	for ia < len(ha) || ib < len(hb) {
		var ca, cb []hunk
		var s, e int
		takeA := ib >= len(hb) || (ia < len(ha) && ha[ia].b0 <= hb[ib].b0)
		if takeA {
			s, e = ha[ia].b0, ha[ia].b1
			ca = append(ca, ha[ia])
			ia++
		} else {
			s, e = hb[ib].b0, hb[ib].b1
			cb = append(cb, hb[ib])
			ib++
		}
		zeroAtEnd := s == e
		joins := func(h hunk) bool {
			return h.b0 < e || (h.b0 == e && (h.b0 == h.b1 || zeroAtEnd))
		}
		for {
			moved := false
			if ia < len(ha) && joins(ha[ia]) {
				ca = append(ca, ha[ia])
				e = max(e, ha[ia].b1)
				zeroAtEnd = zeroAtEnd || ha[ia].b0 == ha[ia].b1 && ha[ia].b0 == e
				ia++
				moved = true
			}
			if ib < len(hb) && joins(hb[ib]) {
				cb = append(cb, hb[ib])
				e = max(e, hb[ib].b1)
				zeroAtEnd = zeroAtEnd || hb[ib].b0 == hb[ib].b1 && hb[ib].b0 == e
				ib++
				moved = true
			}
			if !moved {
				break
			}
		}
		out = append(out, b[pos:s]...)
		pos = e
		switch {
		case len(cb) == 0:
			out = append(out, applyHunks(b, s, e, ca)...)
		case len(ca) == 0:
			out = append(out, applyHunks(b, s, e, cb)...)
		default:
			ra, rb := applyHunks(b, s, e, ca), applyHunks(b, s, e, cb)
			if sameToks(ra, rb) {
				out = append(out, ra...)
				continue
			}
			conflicts++
			out = append(out, markLocal+"\n"+withNL(ra)+markSplit+"\n"+withNL(rb)+markRemote+"\n")
		}
	}
	out = append(out, b[pos:]...)
	return strings.Join(out, ""), conflicts
}

// hasMarkers reports whether text still carries an unresolved conflict region.
func hasMarkers(s string) bool {
	t := "\n" + s
	return strings.Contains(t, "\n"+markLocal) && strings.Contains(t, "\n"+markRemote)
}
