package pack

import (
	"math"
	"sort"
)

const (
	bm25K1 = 1.2
	bm25B  = 0.75
	// maxQueryTerms bounds query cost when a task is a whole diff.
	maxQueryTerms = 256
)

type doc struct {
	tf map[string]int
	n  int
}

// Index is built per run from sections and never persisted.
type Index struct {
	cfg      Config
	Secs     []Section
	body     []doc
	head     []doc
	dfBody   map[string]int
	dfHead   map[string]int
	avgBody  float64
	avgHead  float64
	shingles []map[string]struct{}
}

func mkDoc(terms []string) doc {
	d := doc{tf: map[string]int{}, n: len(terms)}
	for _, t := range terms {
		d.tf[t]++
	}
	return d
}

func NewIndex(cfg Config, secs []Section) *Index {
	ix := &Index{cfg: cfg, Secs: secs, dfBody: map[string]int{}, dfHead: map[string]int{}}
	var tb, th int
	for _, s := range secs {
		b, h := mkDoc(Terms(s.Text)), mkDoc(Terms(s.Path+" "+s.Heading))
		for t := range b.tf {
			ix.dfBody[t]++
		}
		for t := range h.tf {
			ix.dfHead[t]++
		}
		tb, th = tb+b.n, th+h.n
		ix.body, ix.head = append(ix.body, b), append(ix.head, h)
	}
	if n := len(secs); n > 0 {
		ix.avgBody, ix.avgHead = float64(tb)/float64(n), float64(th)/float64(n)
	}
	return ix
}

func (ix *Index) bm25(q []string, docs []doc, df map[string]int, avg float64) []float64 {
	n := float64(len(docs))
	out := make([]float64, len(docs))
	for _, t := range q {
		d := float64(df[t])
		if d == 0 {
			continue
		}
		idf := math.Log(1 + (n-d+0.5)/(d+0.5))
		for i, dc := range docs {
			f := float64(dc.tf[t])
			if f == 0 {
				continue
			}
			norm := 1 - bm25B + bm25B*float64(dc.n)/math.Max(avg, 1)
			out[i] += idf * f * (bm25K1 + 1) / (f + bm25K1*norm)
		}
	}
	return out
}

// Scored carries every signal so --explain can show why a section ranked.
type Scored struct {
	ID        int     `json:"-"`
	Score     float64 `json:"score"`
	BM25      float64 `json:"bm25"`
	BM25Rank  int     `json:"bm25_rank,omitempty"`
	PathScore float64 `json:"path_score"`
	PathRank  int     `json:"path_rank,omitempty"`
	FreshRank int     `json:"fresh_rank,omitempty"`
}

// rankOf gives 1 based ranks to ids ordered by vals, best first. Equal values
// share a rank so id order never acts as a hidden signal.
func rankOf(ids []int, vals []float64) map[int]int {
	o := append([]int(nil), ids...)
	sort.SliceStable(o, func(a, b int) bool { return vals[o[a]] > vals[o[b]] })
	r := make(map[int]int, len(o))
	for i, id := range o {
		if i > 0 && vals[id] == vals[o[i-1]] {
			r[id] = r[o[i-1]]
		} else {
			r[id] = i + 1
		}
	}
	return r
}

// Rank scores sections for a task text and returns the relevant ones, best first.
func (ix *Index) Rank(task string) []Scored {
	q := uniq(Terms(task))
	if len(q) > maxQueryTerms {
		q = q[:maxQueryTerms]
	}
	return ix.rankTerms(q)
}

// rankTerms fuses BM25, path and heading BM25, and freshness with reciprocal rank fusion.
func (ix *Index) rankTerms(q []string) []Scored {
	bm := ix.bm25(q, ix.body, ix.dfBody, ix.avgBody)
	pm := ix.bm25(q, ix.head, ix.dfHead, ix.avgHead)
	var bIDs, pIDs, cand []int
	for i := range ix.Secs {
		if bm[i] > 0 {
			bIDs = append(bIDs, i)
		}
		if pm[i] > 0 {
			pIDs = append(pIDs, i)
		}
		if bm[i] > 0 || pm[i] > 0 {
			cand = append(cand, i)
		}
	}
	br, pr := rankOf(bIDs, bm), rankOf(pIDs, pm)
	// Freshness ties share a rank so an unversioned corpus gets no arbitrary edge.
	fr := map[int]int{}
	for _, i := range cand {
		if ix.Secs[i].Mtime == 0 {
			continue
		}
		rk := 1
		for _, j := range cand {
			if ix.Secs[j].Mtime > ix.Secs[i].Mtime {
				rk++
			}
		}
		fr[i] = rk
	}
	k := ix.cfg.RRFK
	out := make([]Scored, 0, len(cand))
	for _, i := range cand {
		s := Scored{ID: i, BM25: bm[i], BM25Rank: br[i], PathScore: pm[i], PathRank: pr[i], FreshRank: fr[i]}
		if s.BM25Rank > 0 {
			s.Score += ix.cfg.WeightBM25 / (k + float64(s.BM25Rank))
		}
		if s.PathRank > 0 {
			s.Score += ix.cfg.WeightPath / (k + float64(s.PathRank))
		}
		if s.FreshRank > 0 {
			s.Score += ix.cfg.WeightFresh / (k + float64(s.FreshRank))
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Score > out[b].Score })
	return out
}

// shingleSet is the set of word n-grams of a section, used for near-duplicate checks.
func (ix *Index) shingleSet(id int) map[string]struct{} {
	if ix.shingles == nil {
		ix.shingles = make([]map[string]struct{}, len(ix.Secs))
	}
	if ix.shingles[id] != nil {
		return ix.shingles[id]
	}
	ts := Terms(ix.Secs[id].Text)
	n := ix.cfg.Shingle
	set := map[string]struct{}{}
	if len(ts) < n {
		set[joinTerms(ts)] = struct{}{}
	}
	for i := 0; i+n <= len(ts); i++ {
		set[joinTerms(ts[i:i+n])] = struct{}{}
	}
	ix.shingles[id] = set
	return set
}

func joinTerms(ts []string) string {
	n := 0
	for _, t := range ts {
		n += len(t) + 1
	}
	b := make([]byte, 0, n)
	for _, t := range ts {
		b = append(b, t...)
		b = append(b, ' ')
	}
	return string(b)
}

// Jaccard overlap of two sections' shingle sets.
func (ix *Index) Jaccard(a, b int) float64 {
	sa, sb := ix.shingleSet(a), ix.shingleSet(b)
	if len(sa) == 0 || len(sb) == 0 {
		return 0
	}
	if len(sa) > len(sb) {
		sa, sb = sb, sa
	}
	inter := 0
	for k := range sa {
		if _, ok := sb[k]; ok {
			inter++
		}
	}
	return float64(inter) / float64(len(sa)+len(sb)-inter)
}
