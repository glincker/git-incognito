package bench

import (
	"encoding/json"
	"fmt"
	"os"
)

// ForBaseline strips the machine-dependent parts so the file is stable.
func (r *Report) ForBaseline() *Report {
	c := *r
	c.Latency, c.Sweep = nil, nil
	return &c
}

func (r *Report) WriteJSON(path string) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func ReadBaseline(path string) (*Report, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r Report
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("baseline %s: %w", path, err)
	}
	if r.Schema != ReportSchema {
		return nil, fmt.Errorf("baseline %s: schema %d, want %d", path, r.Schema, ReportSchema)
	}
	return &r, nil
}

// Compare lists the regressions of cur against base: recall that dropped by
// more than the point tolerance, or false positives that rose by more than
// the per 1,000 tolerance. An empty result means the gate passes.
func Compare(base, cur *Report, tol Tolerances) []string {
	var out []string
	have := map[string]TransformResult{}
	for _, t := range cur.Transforms {
		have[t.Name] = t
	}
	for _, b := range base.Transforms {
		c, ok := have[b.Name]
		if !ok {
			out = append(out, fmt.Sprintf("%s: missing from this run", b.Name))
			continue
		}
		if drop := (ratio(b.Rate) - ratio(c.Rate)) * 100; drop > tol.RecallPoints {
			out = append(out, fmt.Sprintf("%s: recall %.1f%% -> %.1f%% (down %.1f points, limit %.1f)",
				b.Name, ratio(b.Rate)*100, ratio(c.Rate)*100, drop, tol.RecallPoints))
		}
	}
	for _, s := range []struct {
		name      string
		base, cur Rate
	}{{"clean", base.Clean.Rate, cur.Clean.Rate}, {"hard", base.Hard.Rate, cur.Hard.Rate}} {
		if rise := per1000(s.cur) - per1000(s.base); rise > tol.FPPer1000 {
			out = append(out, fmt.Sprintf("%s: false positives %.2f -> %.2f per 1000 (up %.2f, limit %.2f)",
				s.name, per1000(s.base), per1000(s.cur), rise, tol.FPPer1000))
		}
	}
	return out
}

func ratio(r Rate) float64 {
	if r.N == 0 {
		return 0
	}
	return float64(r.Hits) / float64(r.N)
}

func per1000(r Rate) float64 { return ratio(r) * 1000 }
