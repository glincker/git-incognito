package bench

import (
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glincker/git-incognito/internal/guard"
)

// ReportSchema is the version of the JSON report and baseline file.
const ReportSchema = 1

const boilerPool = 12

// Rate is a hit count with its 95 percent Wilson interval.
type Rate struct {
	N    int     `json:"n"`
	Hits int     `json:"hits"`
	Rate float64 `json:"rate"`
	Lo   float64 `json:"lo"`
	Hi   float64 `json:"hi"`
}

func newRate(hits, n int) Rate {
	lo, hi := Wilson(hits, n)
	r := 0.0
	if n > 0 {
		r = float64(hits) / float64(n)
	}
	return Rate{N: n, Hits: hits, Rate: round4(r), Lo: round4(lo), Hi: round4(hi)}
}

type TransformResult struct {
	Name string `json:"name"`
	Rate
}

// CleanResult counts flagged clean diffs. Per1000 and its bounds are scaled.
type CleanResult struct {
	Rate
	Per1000 float64 `json:"per_1000"`
	Lo1000  float64 `json:"lo_per_1000"`
	Hi1000  float64 `json:"hi_per_1000"`
}

// Latency is the only machine-dependent part of a report.
type Latency struct {
	MedianUS      int64 `json:"median_us"`
	P95US         int64 `json:"p95_us"`
	IndexBuildMS  int64 `json:"index_build_ms"`
	CasesMeasured int   `json:"cases_measured"`
}

type SweepRow struct {
	Avg         int     `json:"chunk_avg"`
	MinMatches  int     `json:"min_matches"`
	MinPercent  int     `json:"min_percent"`
	MeanRecall  float64 `json:"mean_recall"`
	FPPer1000   float64 `json:"fp_per_1000"`
	HardPer1000 float64 `json:"hard_per_1000"`
	IndexChunks int     `json:"index_chunks"`
	Default     bool    `json:"default,omitempty"`
}

type Report struct {
	Schema      int               `json:"schema"`
	Config      Config            `json:"config"`
	Params      guard.Params      `json:"params"`
	MinMatches  int               `json:"min_matches"`
	MinPercent  int               `json:"min_percent"`
	IndexChunks int               `json:"index_chunks"`
	Transforms  []TransformResult `json:"transforms"`
	Clean       CleanResult       `json:"clean"`
	Hard        CleanResult       `json:"hard"`
	Latency     *Latency          `json:"latency,omitempty"`
	Sweep       []SweepRow        `json:"sweep,omitempty"`
}

// Options select what Run measures.
type Options struct {
	Config Config
	Params guard.Params
	Th     guard.Thresholds
	Sweep  bool
	Timing bool
}

const (
	caseClean = -1
	caseHard  = -2
)

type benchCase struct {
	transform int // index into Transforms, or caseClean, caseHard
	files     []guard.File
}

func streamOf(name string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(name))
	return h.Sum64()
}

func rng(seed uint64, name string) *rand.Rand { return rand.New(rand.NewPCG(seed, streamOf(name))) }

// diff makes unrelated added text. A hard diff also carries one passage from
// the shared pool, which may live in exactly one private note.
func (g *gen) diff(boiler []string, hard bool) []guard.File {
	n := 1 + g.r.IntN(3)
	files := make([]guard.File, n)
	for i := range files {
		files[i] = guard.File{
			Path:  fmt.Sprintf("src/%s/%s.go", g.word(), g.word()),
			Added: g.cleanFile(500+g.r.IntN(2000), boiler, hard && i == 0),
		}
	}
	return files
}

// unit picks a run of whole lines from one note, at least size bytes long.
func unit(g *gen, notes []string, size int) string {
	ls := lines(notes[g.r.IntN(len(notes))])
	start := g.r.IntN(len(ls))
	for start > 0 && lenFrom(ls, start) < size {
		start--
	}
	var out []string
	n := 0
	for _, l := range ls[start:] {
		if n >= size {
			break
		}
		out = append(out, l)
		n += len(l) + 1
	}
	return unlines(out)
}

func insert(g *gen, files []guard.File, text string) {
	f := &files[g.r.IntN(len(files))]
	ls := strings.SplitAfter(f.Added, "\n")
	k := g.r.IntN(len(ls) + 1)
	f.Added = strings.Join(ls[:k], "") + text + strings.Join(ls[k:], "")
}

type corpus struct {
	notes []string
	cases []benchCase
}

func buildCorpus(cfg Config) corpus {
	base := newGen(rng(cfg.Seed, "vocab"))
	ng := base.with(rng(cfg.Seed, "notes"))
	boiler := ng.boilerplate(boilerPool)
	var c corpus
	for i := 0; i < cfg.Notes; i++ {
		target := cfg.NoteBytes/2 + ng.r.IntN(cfg.NoteBytes)
		c.notes = append(c.notes, ng.note(target, boiler))
	}
	for ti, t := range Transforms {
		g := base.with(rng(cfg.Seed, "t:"+t.Name))
		tc := &tctx{R: g.r, G: g, EditPct: cfg.EditPct, ReorderPct: cfg.ReorderPct}
		for i := 0; i < cfg.Cases; i++ {
			files := g.diff(boiler, false)
			insert(g, files, t.Apply(tc, unit(g, c.notes, cfg.UnitBytes)))
			c.cases = append(c.cases, benchCase{ti, files})
		}
	}
	cg := base.with(rng(cfg.Seed, "clean"))
	for i := 0; i < cfg.Clean; i++ {
		c.cases = append(c.cases, benchCase{caseClean, cg.diff(boiler, false)})
	}
	for i := 0; i < cfg.Hard; i++ {
		c.cases = append(c.cases, benchCase{caseHard, cg.diff(boiler, true)})
	}
	return c
}

func writeNotes(dir string, notes []string) error {
	for i, n := range notes {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("note-%03d.md", i)), []byte(n), 0o600); err != nil {
			return err
		}
	}
	return nil
}

type tally struct {
	hits  []int
	total []int
	fp    int
	clean int
	hardF int
	hard  int
	times []time.Duration
}

func evaluate(sc *guard.Scanner, cases []benchCase, timing bool) tally {
	t := tally{hits: make([]int, len(Transforms)), total: make([]int, len(Transforms))}
	for _, c := range cases {
		start := time.Now()
		flagged := false
		for _, f := range sc.Added(c.files, "") {
			if f.Kind == guard.KindFingerprint {
				flagged = true
				break
			}
		}
		if timing {
			t.times = append(t.times, time.Since(start))
		}
		switch c.transform {
		case caseClean:
			t.clean++
			if flagged {
				t.fp++
			}
			continue
		case caseHard:
			t.hard++
			if flagged {
				t.hardF++
			}
			continue
		}
		t.total[c.transform]++
		if flagged {
			t.hits[c.transform]++
		}
	}
	return t
}

func (t tally) meanRecall() float64 {
	sum := 0.0
	for i := range t.hits {
		if t.total[i] > 0 {
			sum += float64(t.hits[i]) / float64(t.total[i])
		}
	}
	return sum / float64(len(t.hits))
}

func per1000Of(fp, n int) float64 {
	if n == 0 {
		return 0
	}
	return float64(fp) * 1000 / float64(n)
}

func (t tally) per1000() float64     { return per1000Of(t.fp, t.clean) }
func (t tally) hardPer1000() float64 { return per1000Of(t.hardF, t.hard) }

func newClean(fp, n int) CleanResult {
	lo, hi := Wilson(fp, n)
	return CleanResult{Rate: newRate(fp, n), Per1000: round4(per1000Of(fp, n)), Lo1000: round4(lo * 1000), Hi1000: round4(hi * 1000)}
}

// Run measures the guard once and, with Sweep, over a grid of parameters.
func Run(o Options) (*Report, error) {
	cfg := o.Config
	corp := buildCorpus(cfg)
	dir, err := os.MkdirTemp("", "gi-bench-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := writeNotes(dir, corp.notes); err != nil {
		return nil, err
	}

	built := time.Now()
	ix := guard.Build(dir, o.Params)
	buildTime := time.Since(built)
	sc := &guard.Scanner{Idx: ix, Th: o.Th}
	t := evaluate(sc, corp.cases, o.Timing)

	rep := &Report{
		Schema: ReportSchema, Config: cfg, Params: ix.Params,
		MinMatches: o.Th.MinMatches, MinPercent: o.Th.MinPercent, IndexChunks: ix.Len(),
	}
	for i, tr := range Transforms {
		rep.Transforms = append(rep.Transforms, TransformResult{tr.Name, newRate(t.hits[i], t.total[i])})
	}
	rep.Clean, rep.Hard = newClean(t.fp, t.clean), newClean(t.hardF, t.hard)
	if o.Timing {
		rep.Latency = &Latency{
			MedianUS:      Percentile(t.times, 0.5).Microseconds(),
			P95US:         Percentile(t.times, 0.95).Microseconds(),
			IndexBuildMS:  buildTime.Milliseconds(),
			CasesMeasured: len(t.times),
		}
	}
	if o.Sweep {
		rep.Sweep, err = sweep(o, corp, dir)
	}
	return rep, err
}

func sweep(o Options, corp corpus, dir string) ([]SweepRow, error) {
	var rows []SweepRow
	for _, avg := range envList(EnvSweepAvg, DefSweepAvg) {
		p := o.Params
		p.Avg = avg
		ix := guard.Build(dir, p)
		for _, mm := range envList(EnvSweepMatch, DefSweepMatch) {
			for _, mp := range envList(EnvSweepPct, DefSweepPct) {
				sc := &guard.Scanner{Idx: ix, Th: guard.Thresholds{MinMatches: mm, MinPercent: mp}}
				t := evaluate(sc, corp.cases, false)
				rows = append(rows, SweepRow{
					Avg: avg, MinMatches: mm, MinPercent: mp,
					MeanRecall: round4(t.meanRecall()), FPPer1000: round4(t.per1000()), HardPer1000: round4(t.hardPer1000()), IndexChunks: ix.Len(),
					Default: avg == o.Params.Avg && mm == o.Th.MinMatches && mp == o.Th.MinPercent,
				})
			}
		}
	}
	return rows, nil
}
