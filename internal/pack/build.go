package pack

import (
	"fmt"
	"strings"
)

// Tier names how much of a section is in the pack.
const (
	TierFull    = "full"
	TierSummary = "summary"
	TierPointer = "pointer"
)

// Item is one included section as rendered into the pack.
type Item struct {
	Path    string `json:"path"`
	Heading string `json:"heading,omitempty"`
	Line    int    `json:"line"`
	Tier    string `json:"tier"`
	Pinned  bool   `json:"pinned,omitempty"`
	Tokens  int    `json:"tokens"`
	Signals Scored `json:"signals"`
	Text    string `json:"text"`
}

// Dropped records a section that was not included, and why.
type Dropped struct {
	Label  string `json:"section"`
	Reason string `json:"reason"`
}

// Result is a finished pack. Used counts the rendered body, so Used <= Budget always.
type Result struct {
	Schema        int       `json:"schema"`
	Task          string    `json:"task,omitempty"`
	Budget        int       `json:"budget"`
	Used          int       `json:"used_tokens"`
	BytesPerToken float64   `json:"bytes_per_token"`
	Sections      int       `json:"sections_indexed"`
	Candidates    int       `json:"candidates"`
	Items         []Item    `json:"items"`
	Dropped       []Dropped `json:"dropped,omitempty"`
}

// Markdown is the pack body an agent receives.
func (r Result) Markdown() string {
	var b strings.Builder
	for _, it := range r.Items {
		b.WriteString(it.Text)
	}
	return b.String()
}

func (ix *Index) renderFull(s Section) string {
	return "==> " + s.Label() + " [full] <==\n" + s.Text + "\n\n"
}

func (ix *Index) renderSummary(s Section) string {
	var lines []string
	for i, l := range strings.Split(s.Text, "\n") {
		if i == 0 && headingRe.MatchString(l) {
			continue
		}
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
		if len(lines) >= ix.cfg.SummaryLines {
			break
		}
	}
	body := strings.Join(lines, "\n")
	if len(body) > ix.cfg.SummaryBytes {
		body = strings.ToValidUTF8(body[:ix.cfg.SummaryBytes], "")
	}
	return "==> " + s.Label() + " [summary] <==\n" + body + "\n...\n\n"
}

func (ix *Index) renderPointer(s Section) string { return "see " + s.pointer() + "\n" }

type packer struct {
	ix      *Index
	budget  int
	used    int
	res     *Result
	explain bool
}

func (p *packer) fits(piece string, limit int) bool {
	return p.used+p.ix.cfg.TokensFor(len(piece)) <= limit
}

func (p *packer) add(s Section, sc Scored, tier, piece string) {
	t := p.ix.cfg.TokensFor(len(piece))
	p.used += t
	p.res.Items = append(p.res.Items, Item{Path: s.Path, Heading: s.Heading, Line: s.Line, Tier: tier, Pinned: s.Pinned, Tokens: t, Signals: sc, Text: piece})
}

// shrink places a section at the largest tier that fits under limit, or returns false.
func (p *packer) shrink(s Section, sc Scored, limit int, startFull bool) bool {
	if startFull {
		if piece := p.ix.renderFull(s); p.fits(piece, limit) {
			p.add(s, sc, TierFull, piece)
			return true
		}
	}
	if piece := p.ix.renderSummary(s); p.fits(piece, limit) {
		p.add(s, sc, TierSummary, piece)
		return true
	}
	if piece := p.ix.renderPointer(s); p.fits(piece, limit) {
		p.add(s, sc, TierPointer, piece)
		return true
	}
	return false
}

func (p *packer) drop(s Section, reason string) {
	if p.explain {
		p.res.Dropped = append(p.res.Dropped, Dropped{Label: s.Label(), Reason: reason})
	}
}

// Pack builds the pack for a task. Order: pinned sections (up to a share of the
// budget), ranked sections in full, then summaries and pointers for the rest.
func (ix *Index) Pack(task string, budget int, explain bool) Result {
	cfg := ix.cfg
	budget = cfg.ClampBudget(budget)
	res := Result{Schema: 1, Budget: budget, BytesPerToken: cfg.BytesPerToken, Sections: len(ix.Secs), Items: []Item{}}
	ranked := ix.Rank(task)
	res.Candidates = len(ranked)
	p := &packer{ix: ix, budget: budget, res: &res, explain: explain}

	var pinned []Scored
	byID := map[int]Scored{}
	for _, sc := range ranked {
		byID[sc.ID] = sc
	}
	for i, s := range ix.Secs {
		if s.Pinned {
			pinned = append(pinned, byID[i])
			pinned[len(pinned)-1].ID = i
		}
	}
	var kept []int
	dup := func(id int) (int, bool) {
		for _, k := range kept {
			if ix.Jaccard(id, k) >= cfg.DedupJaccard {
				return k, true
			}
		}
		return 0, false
	}
	pinCap := int(cfg.PinShare * float64(budget))
	if pinCap > budget {
		pinCap = budget
	}
	for _, sc := range pinned {
		s := ix.Secs[sc.ID]
		if k, ok := dup(sc.ID); ok {
			p.drop(s, "duplicate of "+ix.Secs[k].Label())
			continue
		}
		if !p.shrink(s, sc, pinCap, true) {
			p.drop(s, "pinned section over the pinned share of the budget")
			continue
		}
		kept = append(kept, sc.ID)
	}
	var rest []Scored
	for _, sc := range ranked {
		s := ix.Secs[sc.ID]
		if s.Pinned {
			continue
		}
		if len(rest) >= cfg.MaxCandidates {
			p.drop(s, "beyond the candidate cap")
			continue
		}
		if k, ok := dup(sc.ID); ok {
			p.drop(s, "duplicate of "+ix.Secs[k].Label())
			continue
		}
		kept = append(kept, sc.ID)
		rest = append(rest, sc)
	}
	var left []Scored
	for _, sc := range rest {
		s := ix.Secs[sc.ID]
		if piece := ix.renderFull(s); p.fits(piece, budget) {
			p.add(s, sc, TierFull, piece)
		} else {
			left = append(left, sc)
		}
	}
	for _, sc := range left {
		if !p.shrink(ix.Secs[sc.ID], sc, budget, false) {
			p.drop(ix.Secs[sc.ID], fmt.Sprintf("over budget (full would cost %d tokens)", cfg.TokensFor(len(ix.renderFull(ix.Secs[sc.ID])))))
		}
	}
	res.Used = cfg.TokensFor(len(res.Markdown()))
	if explain {
		res.Task = task
	}
	return res
}

// Explain renders the signals behind each choice and the drops.
func (r Result) Explain(max int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "pack: %d items, %d/%d tokens (%.3g bytes per token), %d sections indexed, %d relevant\n", len(r.Items), r.Used, r.Budget, r.BytesPerToken, r.Sections, r.Candidates)
	b.WriteString("included:\n")
	for _, it := range r.Items {
		s := it.Signals
		pin := ""
		if it.Pinned {
			pin = " pinned"
		}
		fmt.Fprintf(&b, "  %-7s %s%s tokens=%d rrf=%.4f bm25=%.2f(#%d) path=%.2f(#%d) fresh=#%d\n", it.Tier, labelOf(it), pin, it.Tokens, s.Score, s.BM25, s.BM25Rank, s.PathScore, s.PathRank, s.FreshRank)
	}
	if len(r.Dropped) > 0 {
		b.WriteString("dropped:\n")
		d := r.Dropped
		for i, x := range d {
			if max > 0 && i >= max {
				fmt.Fprintf(&b, "  ... %d more\n", len(d)-i)
				break
			}
			fmt.Fprintf(&b, "  %s: %s\n", x.Label, x.Reason)
		}
	}
	return b.String()
}

func labelOf(it Item) string { return Section{Path: it.Path, Heading: it.Heading}.Label() }
