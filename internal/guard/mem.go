package guard

import (
	"sort"
	"strconv"
	"time"
)

// BuildFromText fingerprints one in-memory note. It needs no files, so the
// browser playground can use the same chunker as the CLI.
func BuildFromText(note string, p Params) *Index {
	p = p.normalized()
	seen := map[uint64]bool{}
	ix := &Index{Schema: IndexSchema, Version: IndexVersion, Params: p, Built: time.Now().UTC().Format(time.RFC3339)}
	for _, h := range KeyedChunks(p, nil, []byte(note)) {
		if !seen[h] {
			seen[h] = true
			ix.Hashes = append(ix.Hashes, strconv.FormatUint(h, 16))
		}
	}
	sort.Strings(ix.Hashes)
	ix.load()
	return ix
}

// MatchLines returns the 1-based lines of text that sit inside a window of
// lines whose chunks match the index. It is a locator for humans, the verdict
// itself comes from Scanner.Text.
func (s *Scanner) MatchLines(text string, window int) []int {
	if s.Idx == nil || window < 1 {
		return nil
	}
	var lines []string
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			lines = append(lines, text[start:i])
			start = i + 1
		}
	}
	lines = append(lines, text[start:])
	hit := map[int]bool{}
	for i := range lines {
		end := min(i+window, len(lines))
		var buf []byte
		for _, l := range lines[i:end] {
			buf = append(buf, l...)
			buf = append(buf, '\n')
		}
		for _, h := range s.Idx.Tags(buf) {
			if s.Idx.has(h) {
				for j := i; j < end; j++ {
					hit[j+1] = true
				}
				break
			}
		}
	}
	out := make([]int, 0, len(hit))
	for n := range hit {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}
