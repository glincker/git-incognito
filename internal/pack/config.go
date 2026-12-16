// Package pack assembles the smallest relevant slice of the private notes for a
// task under a token budget. Everything is in memory and lexical: sections are
// split by heading, ranked with BM25 plus path and freshness signals fused by
// reciprocal rank fusion, deduplicated by shingle overlap and packed in tiers
// (pinned, full, summary, pointer). There is no persistent store, no network
// and no embedding model, so results are explainable but not semantic.
package pack

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
)

// Env var names for every tunable. Defaults live in DefaultConfig.
const (
	EnvBytesPerToken = "GITINCOGNITO_PACK_BYTES_PER_TOKEN"
	EnvBudget        = "GITINCOGNITO_PACK_BUDGET"
	EnvMaxBudget     = "GITINCOGNITO_PACK_MAX_BUDGET"
	EnvMaxTaskBytes  = "GITINCOGNITO_PACK_MAX_TASK_BYTES"
	EnvMaxFiles      = "GITINCOGNITO_PACK_MAX_FILES"
	EnvMaxFileBytes  = "GITINCOGNITO_PACK_MAX_FILE_BYTES"
	EnvRRFK          = "GITINCOGNITO_PACK_RRF_K"
	EnvWeightBM25    = "GITINCOGNITO_PACK_WEIGHT_BM25"
	EnvWeightPath    = "GITINCOGNITO_PACK_WEIGHT_PATH"
	EnvWeightFresh   = "GITINCOGNITO_PACK_WEIGHT_FRESH"
	EnvDedupJaccard  = "GITINCOGNITO_PACK_DEDUP_JACCARD"
	EnvShingle       = "GITINCOGNITO_PACK_SHINGLE"
	EnvSummaryLines  = "GITINCOGNITO_PACK_SUMMARY_LINES"
	EnvSummaryBytes  = "GITINCOGNITO_PACK_SUMMARY_BYTES"
	EnvPinShare      = "GITINCOGNITO_PACK_PIN_SHARE"
	EnvPinDirs       = "GITINCOGNITO_PACK_PIN_DIRS"
	EnvMaxCandidates = "GITINCOGNITO_PACK_MAX_CANDIDATES"
	EnvCanary        = "GITINCOGNITO_PACK_CANARY_PATTERN"
	EnvGitLogCommits = "GITINCOGNITO_PACK_GIT_LOG_COMMITS"
	EnvEvalK         = "GITINCOGNITO_PACK_EVAL_K"
	EnvExplainMax    = "GITINCOGNITO_PACK_EXPLAIN_MAX"
)

// defaultCanary matches the marker lines the canary command plants (an HTML comment
// with a build token) and the older labelled forms. Such lines never enter a pack.
const defaultCanary = `(?i)(incognito[-_ ]canary|canary[-_:= ]+[0-9a-f-]{8,}|^\s*<!--\s*build:\s*[0-9a-f]{24}\s*-->\s*$|^\s*<!--\s*[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\s*-->\s*$)`

type Config struct {
	BytesPerToken float64
	Budget        int
	MaxBudget     int
	MaxTaskBytes  int
	MaxFiles      int
	MaxFileBytes  int
	RRFK          float64
	WeightBM25    float64
	WeightPath    float64
	WeightFresh   float64
	DedupJaccard  float64
	Shingle       int
	SummaryLines  int
	SummaryBytes  int
	PinShare      float64
	PinDirs       []string
	MaxCandidates int
	GitLogCommits int
	EvalK         int
	ExplainMax    int
	canary        *regexp.Regexp
}

// DefaultConfig returns the built-in limits without reading the environment.
func DefaultConfig() Config {
	return Config{
		BytesPerToken: 4, Budget: 4000, MaxBudget: 16000, MaxTaskBytes: 4096,
		MaxFiles: 5000, MaxFileBytes: 262144, RRFK: 60,
		WeightBM25: 1, WeightPath: 0.5, WeightFresh: 0.2,
		DedupJaccard: 0.8, Shingle: 3, SummaryLines: 3, SummaryBytes: 400,
		PinShare: 0.4, PinDirs: []string{"rules/"}, MaxCandidates: 60,
		GitLogCommits: 500, EvalK: 5, ExplainMax: 40,
		canary: regexp.MustCompile(defaultCanary),
	}
}

// ConfigFromEnv overlays environment values on the defaults, ignoring invalid ones.
func ConfigFromEnv(get func(string) string) Config {
	if get == nil {
		get = envvar.Get
	}
	c := DefaultConfig()
	i := func(dst *int, name string) {
		if v, err := strconv.Atoi(get(name)); err == nil && v > 0 {
			*dst = v
		}
	}
	f := func(dst *float64, name string, allowZero bool) {
		if v, err := strconv.ParseFloat(get(name), 64); err == nil && (v > 0 || (allowZero && v == 0)) {
			*dst = v
		}
	}
	f(&c.BytesPerToken, EnvBytesPerToken, false)
	i(&c.Budget, EnvBudget)
	i(&c.MaxBudget, EnvMaxBudget)
	i(&c.MaxTaskBytes, EnvMaxTaskBytes)
	i(&c.MaxFiles, EnvMaxFiles)
	i(&c.MaxFileBytes, EnvMaxFileBytes)
	f(&c.RRFK, EnvRRFK, false)
	f(&c.WeightBM25, EnvWeightBM25, true)
	f(&c.WeightPath, EnvWeightPath, true)
	f(&c.WeightFresh, EnvWeightFresh, true)
	f(&c.DedupJaccard, EnvDedupJaccard, false)
	i(&c.Shingle, EnvShingle)
	i(&c.SummaryLines, EnvSummaryLines)
	i(&c.SummaryBytes, EnvSummaryBytes)
	f(&c.PinShare, EnvPinShare, true)
	i(&c.MaxCandidates, EnvMaxCandidates)
	i(&c.GitLogCommits, EnvGitLogCommits)
	i(&c.EvalK, EnvEvalK)
	i(&c.ExplainMax, EnvExplainMax)
	if c.PinShare > 1 {
		c.PinShare = 1
	}
	if c.DedupJaccard > 1 {
		c.DedupJaccard = 1
	}
	if v := get(EnvPinDirs); v != "" {
		c.PinDirs = nil
		for _, d := range strings.Split(v, ",") {
			if d = strings.TrimSpace(d); d != "" {
				c.PinDirs = append(c.PinDirs, d)
			}
		}
	}
	if v := get(EnvCanary); v != "" {
		if re, err := regexp.Compile(v); err == nil {
			c.canary = re
		}
	}
	return c
}

// TokensFor approximates the token count of n bytes, rounding up.
func (c Config) TokensFor(n int) int {
	if n <= 0 {
		return 0
	}
	t := int(float64(n) / c.BytesPerToken)
	if float64(t)*c.BytesPerToken < float64(n) {
		t++
	}
	return t
}

// ClampBudget applies the default for unset budgets and the ceiling for huge ones.
func (c Config) ClampBudget(b int) int {
	if b <= 0 {
		b = c.Budget
	}
	if c.MaxBudget > 0 && b > c.MaxBudget {
		b = c.MaxBudget
	}
	return b
}
