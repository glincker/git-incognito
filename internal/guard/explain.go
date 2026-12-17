package guard

import (
	"sort"
	"strings"
)

// EnvExplainMaxLines caps how many added lines of one file are searched for
// matching ranges. Larger files still produce a finding, without ranges.
const EnvExplainMaxLines = "GITINCOGNITO_GUARD_EXPLAIN_MAX_LINES"

// DefExplainMaxLines is the default for EnvExplainMaxLines.
const DefExplainMaxLines = 4000

// LineRange is an inclusive range of lines in the changed file.
type LineRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// spans finds the added line ranges that carry fingerprints from the notes.
// It prints positions only, never text, so a CI log does not repeat the leak.
func (s *Scanner) spans(f File) []LineRange {
	if s.Idx == nil || len(f.Lines) == 0 {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(f.Added, "\n"), "\n")
	n := len(lines)
	if n != len(f.Lines) || n > envInt(EnvExplainMaxLines, DefExplainMaxLines) {
		return nil
	}
	p := s.Idx.Params
	want := max(p.WinK+p.Win, p.Avg2)
	size := make([]int, n)
	for i, l := range lines {
		size[i] = len(Normalize([]byte(l)))
	}
	hit := make([]bool, n)
	for i := 0; i < n; i++ {
		j, sum := i, size[i]
		for sum < want && j+1 < n {
			j++
			sum += size[j]
		}
		if m, _ := s.match(strings.Join(lines[i:j+1], "\n")); m > 0 {
			for k := i; k <= j; k++ {
				hit[k] = true
			}
		}
	}
	var out []LineRange
	for a := 0; a < n; {
		if !hit[a] {
			a++
			continue
		}
		b := a
		for b+1 < n && hit[b+1] {
			b++
		}
		out = append(out, s.trim(lines, f.Lines, a, b)...)
		a = b + 1
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// trim shrinks a flagged run to the lines that still match, by binary search
// on each edge, then splits it where the changed file has a gap.
func (s *Scanner) trim(lines []string, nums []int, a, b int) []LineRange {
	count := func(x, y int) int {
		m, _ := s.match(strings.Join(lines[x:y+1], "\n"))
		return m
	}
	if base := count(a, b); base > 0 {
		lo, hi := a, b
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if count(mid, b) >= base {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		a = lo
		lo, hi = a, b
		for lo < hi {
			mid := (lo + hi) / 2
			if count(a, mid) >= base {
				hi = mid
			} else {
				lo = mid + 1
			}
		}
		b = lo
	}
	var out []LineRange
	start := a
	for k := a + 1; k <= b+1; k++ {
		if k > b || nums[k] != nums[k-1]+1 {
			out = append(out, LineRange{nums[start], nums[k-1]})
			start = k
		}
	}
	return out
}
