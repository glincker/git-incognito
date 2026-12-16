package pack

import (
	"errors"
	"path"
	"sort"
	"strings"
)

// Related is one note that resembles or links to another.
type Related struct {
	Path   string  `json:"path"`
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}

const relatedTerms = 48

// cleanNotePath rejects absolute paths, parent hops and git internals.
func cleanNotePath(rel string) (string, error) {
	if rel == "" || strings.ContainsAny(rel, "\x00\\") || strings.HasPrefix(rel, "/") {
		return "", errors.New("invalid path")
	}
	for _, p := range strings.Split(rel, "/") {
		if p == ".." || isHiddenGit(p) {
			return "", errors.New("path is not allowed")
		}
	}
	return path.Clean(rel), nil
}

// RelatedTo lists notes similar to the one at rel (by its most telling terms)
// plus notes that mention its file name. The note itself is excluded.
func (c Config) RelatedTo(root, rel string, max int) ([]Related, error) {
	rel, err := cleanNotePath(rel)
	if err != nil {
		return nil, err
	}
	secs, _, err := c.Load(root)
	if err != nil {
		return nil, err
	}
	ix := NewIndex(c, secs)
	tf := map[string]int{}
	found := false
	for _, s := range secs {
		if s.Path == rel {
			found = true
			for _, t := range Terms(s.Path + " " + s.Heading + " " + s.Text) {
				tf[t]++
			}
		}
	}
	if !found {
		return nil, errors.New("note not found")
	}
	terms := make([]string, 0, len(tf))
	for t := range tf {
		terms = append(terms, t)
	}
	sort.Slice(terms, func(i, j int) bool {
		if tf[terms[i]] != tf[terms[j]] {
			return tf[terms[i]] > tf[terms[j]]
		}
		return terms[i] < terms[j]
	})
	if len(terms) > relatedTerms {
		terms = terms[:relatedTerms]
	}
	best := map[string]*Related{}
	var top float64
	for _, sc := range ix.rankTerms(terms) {
		p := secs[sc.ID].Path
		if p == rel || sc.BM25 <= 0 {
			continue
		}
		if r, ok := best[p]; !ok || sc.BM25 > r.Score {
			best[p] = &Related{Path: p, Score: sc.BM25, Reason: "similar text"}
		}
	}
	for _, r := range best {
		top = max2(top, r.Score)
	}
	base := path.Base(rel)
	for _, s := range secs {
		if s.Path == rel || !strings.Contains(s.Text, base) {
			continue
		}
		if r, ok := best[s.Path]; ok {
			r.Score += top / 2
			r.Reason = "similar text, links here"
		} else {
			best[s.Path] = &Related{Path: s.Path, Score: top / 2, Reason: "links here"}
		}
	}
	out := make([]Related, 0, len(best))
	for _, r := range best {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Path < out[j].Path
	})
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out, nil
}

func max2(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
