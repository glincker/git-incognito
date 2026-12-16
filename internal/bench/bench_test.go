package bench

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glincker/git-incognito/internal/guard"
)

// isolate removes any developer tuning so defaults are what the test sees.
func isolate(t *testing.T) {
	t.Helper()
	for _, n := range []string{
		guard.EnvChunkAvg, guard.EnvChunkMin, guard.EnvChunkMax, guard.EnvSkipBelow, guard.EnvMaxFileKB,
		guard.EnvMinMatches, guard.EnvMinPercent,
		EnvNotes, EnvCases, EnvClean, EnvHard, EnvNoteBytes, EnvUnitBytes, EnvEditPct, EnvReorderPct,
		EnvTolRecall, EnvTolFP, EnvSweepAvg, EnvSweepMatch, EnvSweepPct,
	} {
		t.Setenv(n, "")
	}
}

func small(seed uint64) Config {
	return Config{Seed: seed, Notes: 12, Cases: 20, Clean: 40, Hard: 20, NoteBytes: DefNoteBytes,
		UnitBytes: DefUnitBytes, EditPct: DefEditPct, ReorderPct: DefReorderPct}
}

func opts(cfg Config) Options {
	return Options{Config: cfg, Params: guard.ParamsFromEnv(), Th: guard.ThresholdsFromEnv()}
}

func TestWilsonKnownValues(t *testing.T) {
	cases := []struct {
		hits, n int
		lo, hi  float64
	}{
		{0, 10, 0, 0.2775},
		{10, 10, 0.7225, 1},
		{5, 10, 0.2366, 0.7634},
		{50, 100, 0.4038, 0.5962},
	}
	for _, c := range cases {
		lo, hi := Wilson(c.hits, c.n)
		if math.Abs(lo-c.lo) > 5e-4 || math.Abs(hi-c.hi) > 5e-4 {
			t.Errorf("Wilson(%d,%d) = %.4f, %.4f; want %.4f, %.4f", c.hits, c.n, lo, hi, c.lo, c.hi)
		}
	}
	if lo, hi := Wilson(0, 0); lo != 0 || hi != 0 {
		t.Errorf("empty sample should give 0, 0, got %v %v", lo, hi)
	}
}

func TestPercentile(t *testing.T) {
	var d []time.Duration
	for i := 1; i <= 100; i++ {
		d = append(d, time.Duration(i)*time.Microsecond)
	}
	if got := Percentile(d, 0.5); got != 50*time.Microsecond {
		t.Errorf("median = %v", got)
	}
	if got := Percentile(d, 0.95); got != 95*time.Microsecond {
		t.Errorf("p95 = %v", got)
	}
}

func TestSeedIsDeterministic(t *testing.T) {
	isolate(t)
	a, err := Run(opts(small(7)))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Run(opts(small(7)))
	c, _ := Run(opts(small(8)))
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same seed must give the same report")
	}
	if reflect.DeepEqual(a.Transforms, c.Transforms) && a.IndexChunks == c.IndexChunks {
		t.Fatal("a different seed should change the corpus")
	}
}

func TestTransforms(t *testing.T) {
	isolate(t)
	cfg := small(3)
	corp := buildCorpus(cfg)
	g := newGen(rng(cfg.Seed, "vocab")).with(rng(cfg.Seed, "tx"))
	c := &tctx{R: g.r, G: g, EditPct: 50, ReorderPct: 50}
	src := unit(g, corp.notes, 2000)
	byName := map[string]Transform{}
	for _, tr := range Transforms {
		byName[tr.Name] = tr
	}
	apply := func(name string) string { return byName[name].Apply(c, src) }

	if apply("verbatim") != src {
		t.Error("verbatim must not change text")
	}
	if got := apply("crlf"); strings.ReplaceAll(got, "\r\n", "\n") != src || !strings.Contains(got, "\r\n") {
		t.Error("crlf should only change line endings")
	}
	if got := apply("case_lower"); got != strings.ToLower(src) || got == src {
		t.Error("case_lower should lower the text and differ from the source")
	}
	if got := apply("reflow"); got == src || !slices.Equal(strings.Fields(got), strings.Fields(src)) {
		t.Error("reflow should move line breaks and keep every word")
	}
	if got := apply("whitespace"); got == src || !slices.Equal(strings.Fields(got), strings.Fields(src)) {
		t.Error("whitespace should keep every word and change spacing")
	}
	if got := apply("reorder"); got == src || !slices.Equal(sorted(lines(got)), sorted(lines(src))) {
		t.Error("reorder should keep the same lines in another order")
	}
	got := apply("comment_wrap")
	for _, l := range lines(got) {
		if !strings.HasPrefix(l, "// ") {
			t.Fatalf("line without comment prefix: %q", l)
		}
	}
	if len(lines(got)) != len(lines(src)) {
		t.Error("comment_wrap must keep the line count")
	}
	for name, pct := range map[string]int{"excerpt_25": 25, "excerpt_50": 50, "excerpt_75": 75} {
		got := apply(name)
		if !strings.Contains(src, got) {
			t.Errorf("%s is not a contiguous piece of the source", name)
		}
		if lo, hi := len(src)*pct/100, len(src)*pct/100+200; len(got) < lo || len(got) > hi {
			t.Errorf("%s length %d outside %d..%d", name, len(got), lo, hi)
		}
	}
	got = apply("rename_edit")
	if got == src || len(strings.Fields(got)) != len(strings.Fields(src)) {
		t.Error("rename_edit should change words and keep the word count")
	}
	got = apply("mixed")
	pos := 0
	for _, p := range strings.Split(strings.TrimRight(src, "\n"), "\n\n") {
		i := strings.Index(got[pos:], p)
		if i < 0 {
			t.Fatal("mixed lost or reordered a private paragraph")
		}
		pos += i + len(p)
	}
	if len(got) <= len(src) {
		t.Error("mixed should add unrelated paragraphs")
	}
}

func sorted(s []string) []string { s = slices.Clone(s); slices.Sort(s); return s }

func TestVerbatimLeaksAreCaughtAndPlainDiffsAreNot(t *testing.T) {
	isolate(t)
	rep, err := Run(opts(small(1)))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]TransformResult{}
	for _, tr := range rep.Transforms {
		by[tr.Name] = tr
	}
	if r := by["verbatim"].Rate.Rate; r < 0.8 {
		t.Errorf("verbatim recall %.2f is far below the expected level", r)
	}
	if rep.Clean.Hits != 0 {
		t.Errorf("plain clean diffs should not be flagged, got %d", rep.Clean.Hits)
	}
}

func TestDefaultCorpusRuntime(t *testing.T) {
	isolate(t)
	start := time.Now()
	o := opts(ConfigFromEnv(1))
	o.Sweep, o.Timing = true, true
	rep, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	// Budget is a smoke limit, not a benchmark: slow shared runners need room.
	budget := 45 * time.Second
	if v, err := strconv.Atoi(os.Getenv("GITINCOGNITO_BENCH_RUNTIME_BUDGET_SECS")); err == nil && v > 0 {
		budget = time.Duration(v) * time.Second
	}
	if d := time.Since(start); d > budget {
		t.Errorf("default corpus with a sweep took %v (budget %v)", d, budget)
	}
	if rep.Latency == nil || len(rep.Sweep) != 36 {
		t.Errorf("want latency and 36 sweep rows, got %v and %d", rep.Latency, len(rep.Sweep))
	}
}

func TestCompareGate(t *testing.T) {
	isolate(t)
	base := &Report{
		Transforms: []TransformResult{{"verbatim", newRate(95, 100)}, {"reflow", newRate(30, 100)}},
		Clean:      newClean(0, 300), Hard: newClean(10, 100),
	}
	tol := Tolerances{RecallPoints: 2, FPPer1000: 1}
	same := *base
	if regs := Compare(base, &same, tol); len(regs) != 0 {
		t.Fatalf("identical reports must pass: %v", regs)
	}
	better := &Report{
		Transforms: []TransformResult{{"verbatim", newRate(99, 100)}, {"reflow", newRate(31, 100)}},
		Clean:      newClean(0, 300), Hard: newClean(5, 100),
	}
	if regs := Compare(base, better, tol); len(regs) != 0 {
		t.Fatalf("improvements must pass: %v", regs)
	}
	within := &Report{Transforms: []TransformResult{{"verbatim", newRate(93, 100)}, {"reflow", newRate(30, 100)}}, Clean: base.Clean, Hard: base.Hard}
	if regs := Compare(base, within, tol); len(regs) != 0 {
		t.Fatalf("a drop inside tolerance must pass: %v", regs)
	}
	worse := &Report{
		Transforms: []TransformResult{{"verbatim", newRate(90, 100)}},
		Clean:      newClean(3, 300), Hard: base.Hard,
	}
	regs := Compare(base, worse, tol)
	if len(regs) != 3 {
		t.Fatalf("want recall drop, missing transform and FP rise, got %v", regs)
	}
}

func TestBaselineRoundTripAndGate(t *testing.T) {
	isolate(t)
	rep, err := Run(opts(small(2)))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "base.json")
	if err := rep.ForBaseline().WriteJSON(path); err != nil {
		t.Fatal(err)
	}
	base, err := ReadBaseline(path)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := Run(opts(base.Config))
	if regs := Compare(base, again, TolerancesFromEnv()); len(regs) != 0 {
		t.Fatalf("a rerun of the baseline must pass: %v", regs)
	}
	if err := os.WriteFile(path, []byte(`{"schema":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadBaseline(path); err == nil {
		t.Error("an unknown schema must be rejected")
	}
}
