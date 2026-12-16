// Package bench measures the real guard fingerprint check on a seeded,
// synthetic corpus. A case is one diff, with or without one transformed leak;
// the unit of analysis is the case, so intervals are not narrowed by chunks.
package bench

import (
	"strconv"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
)

// Environment variables and their defaults.
const (
	EnvNotes      = "GITINCOGNITO_BENCH_NOTES"
	EnvCases      = "GITINCOGNITO_BENCH_CASES"
	EnvClean      = "GITINCOGNITO_BENCH_CLEAN"
	EnvHard       = "GITINCOGNITO_BENCH_HARD"
	EnvNoteBytes  = "GITINCOGNITO_BENCH_NOTE_BYTES"
	EnvUnitBytes  = "GITINCOGNITO_BENCH_UNIT_BYTES"
	EnvEditPct    = "GITINCOGNITO_BENCH_EDIT_PCT"
	EnvReorderPct = "GITINCOGNITO_BENCH_REORDER_PCT"
	EnvTolRecall  = "GITINCOGNITO_BENCH_TOL_RECALL"
	EnvTolFP      = "GITINCOGNITO_BENCH_TOL_FP"
	EnvSweepAvg   = "GITINCOGNITO_BENCH_SWEEP_AVG"
	EnvSweepMatch = "GITINCOGNITO_BENCH_SWEEP_MATCHES"
	EnvSweepPct   = "GITINCOGNITO_BENCH_SWEEP_PERCENT"

	DefNotes      = 40
	DefCases      = 100
	DefClean      = 300
	DefHard       = 100
	DefNoteBytes  = 6000
	DefUnitBytes  = 1800
	DefEditPct    = 2
	DefReorderPct = 10
	// Tolerances: recall may drop by this many points, false positives may
	// rise by this many per 1,000 clean diffs, before the gate fails.
	DefTolRecall = 2.0
	DefTolFP     = 1.0

	DefSweepAvg   = "128,256,512"
	DefSweepMatch = "1,2,3,4"
	DefSweepPct   = "25,50,75"
)

// Config holds every generator knob. It is stored in the baseline file so a
// gate run regenerates exactly the corpus the baseline was measured on.
type Config struct {
	Seed       uint64 `json:"seed"`
	Notes      int    `json:"notes"`
	Cases      int    `json:"cases"`
	Clean      int    `json:"clean"`
	Hard       int    `json:"hard"`
	NoteBytes  int    `json:"note_bytes"`
	UnitBytes  int    `json:"unit_bytes"`
	EditPct    int    `json:"edit_pct"`
	ReorderPct int    `json:"reorder_pct"`
}

func envInt(name string, def int) int {
	if v := envvar.Get(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func envFloat(name string, def float64) float64 {
	if v := envvar.Get(name); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 {
			return f
		}
	}
	return def
}

func envList(name, def string) []int {
	v := envvar.Get(name)
	if v == "" {
		v = def
	}
	var out []int
	for _, s := range strings.Split(v, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

// ConfigFromEnv reads the generator knobs for one seed.
func ConfigFromEnv(seed uint64) Config {
	return Config{
		Seed:       seed,
		Notes:      envInt(EnvNotes, DefNotes),
		Cases:      envInt(EnvCases, DefCases),
		Clean:      envInt(EnvClean, DefClean),
		Hard:       envInt(EnvHard, DefHard),
		NoteBytes:  envInt(EnvNoteBytes, DefNoteBytes),
		UnitBytes:  envInt(EnvUnitBytes, DefUnitBytes),
		EditPct:    envInt(EnvEditPct, DefEditPct),
		ReorderPct: envInt(EnvReorderPct, DefReorderPct),
	}
}

// Tolerances are the gate limits, read from the environment.
type Tolerances struct {
	RecallPoints float64
	FPPer1000    float64
}

func TolerancesFromEnv() Tolerances {
	return Tolerances{
		RecallPoints: envFloat(EnvTolRecall, DefTolRecall),
		FPPer1000:    envFloat(EnvTolFP, DefTolFP),
	}
}
