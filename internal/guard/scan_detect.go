package guard

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
)

// Env names for the agent file scan. Defaults live next to them.
const (
	EnvScanMaxFileKB     = "GITINCOGNITO_SCAN_MAX_FILE_KB"
	EnvScanMaxFiles      = "GITINCOGNITO_SCAN_MAX_FILES"
	EnvScanEntropyMin    = "GITINCOGNITO_SCAN_ENTROPY_MIN"
	EnvScanEntropyLen    = "GITINCOGNITO_SCAN_ENTROPY_LEN"
	EnvScanHistCommits   = "GITINCOGNITO_SCAN_HISTORY_COMMITS"
	EnvScanHistMaxMB     = "GITINCOGNITO_SCAN_HISTORY_MAX_MB"
	EnvScanDoctor        = "GITINCOGNITO_SCAN_DOCTOR"
	DefScanMaxFileKB     = 512
	DefScanMaxFiles      = 2000
	DefScanEntropyMin    = 4.3
	DefScanEntropyLen    = 32
	DefScanHistCommits   = 2000
	DefScanHistMaxMB     = 64
	scanEntropyMinTokLen = 20
)

// ScanSettings holds every limit of the agent file scan.
type ScanSettings struct {
	MaxFileBytes   int
	MaxFiles       int
	EntropyMin     float64
	EntropyLen     int
	HistoryCommits int
	HistoryBytes   int
}

func ScanSettingsFromEnv() ScanSettings {
	st := ScanSettings{
		MaxFileBytes:   envInt(EnvScanMaxFileKB, DefScanMaxFileKB) * 1024,
		MaxFiles:       envInt(EnvScanMaxFiles, DefScanMaxFiles),
		EntropyMin:     DefScanEntropyMin,
		EntropyLen:     envInt(EnvScanEntropyLen, DefScanEntropyLen),
		HistoryCommits: envInt(EnvScanHistCommits, DefScanHistCommits),
		HistoryBytes:   envInt(EnvScanHistMaxMB, DefScanHistMaxMB) * 1024 * 1024,
	}
	if v := envvar.Get(EnvScanEntropyMin); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			st.EntropyMin = f
		}
	}
	return st
}

type detector struct {
	name string
	re   *regexp.Regexp
	// group is the submatch holding the secret, 0 for the whole match.
	group int
}

var detectors = []detector{
	{"github-token", regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36,255}|github_pat_[A-Za-z0-9_]{50,255})\b`), 0},
	{"gitlab-token", regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}`), 0},
	{"npm-token", regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}\b`), 0},
	{"aws-access-key-id", regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`), 0},
	{"slack-token", regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`), 0},
	{"stripe-key", regexp.MustCompile(`\b[sr]k_(?:live|test)_[A-Za-z0-9]{16,}`), 0},
	{"google-api-key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`), 0},
	{"sk-ant-style-key", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{20,}`), 0},
	{"openai-style-key", regexp.MustCompile(`\bsk-(?:proj-|svcacct-)?[A-Za-z0-9_-]{32,}`), 0},
	{"jwt", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`), 0},
	{"private-key-block", regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----`), 0},
	{"auth-header", regexp.MustCompile(`(?i)authorization:\s*(?:basic|bearer)\s+([A-Za-z0-9._~+/=-]{8,})`), 1},
	{"url-password", regexp.MustCompile(`\b[a-zA-Z][a-zA-Z0-9+.-]*://[^\s/:@'"\\]+:([^\s/@'"\\]{3,})@`), 1},
	{"ssh-password-arg", regexp.MustCompile(`\bsshpass\s+-p\s*['"]?([^\s'"\\]+)`), 1},
}

var (
	keywordRe   = regexp.MustCompile(`(?i)(secret|token|passw|api[_-]?key|credential|auth|bearer)`)
	candidateRe = regexp.MustCompile(`[A-Za-z0-9+/_=-]{` + strconv.Itoa(scanEntropyMinTokLen) + `,}`)
)

// hit is one detected secret. The value never leaves this package unredacted.
type hit struct {
	detector string
	secret   string
	start    int
}

func placeholder(v string) bool {
	switch v[0] {
	case '$', '<', '{', '%', '[', '*':
		return true
	}
	l := strings.ToLower(v)
	for _, p := range []string{"xxx", "password", "changeme", "example", "your", "redacted", "placeholder"} {
		if strings.Contains(l, p) {
			return true
		}
	}
	return false
}

func overlaps(spans [][2]int, a, b int) bool {
	for _, s := range spans {
		if a < s[1] && s[0] < b {
			return true
		}
	}
	return false
}

// detectLine returns the secrets on one line. Token formats win over the
// entropy fallback, which only fires next to a credential-like word.
func detectLine(line string, st ScanSettings) []hit {
	var hits []hit
	var spans [][2]int
	for _, d := range detectors {
		for _, m := range d.re.FindAllStringSubmatchIndex(line, -1) {
			a, b := m[2*d.group], m[2*d.group+1]
			if a < 0 || overlaps(spans, a, b) {
				continue
			}
			v := line[a:b]
			if d.group > 0 && placeholder(v) {
				continue
			}
			spans = append(spans, [2]int{a, b})
			hits = append(hits, hit{d.name, v, a})
		}
	}
	if keywordRe.MatchString(line) {
		for _, m := range candidateRe.FindAllStringIndex(line, -1) {
			v := line[m[0]:m[1]]
			if len(v) < st.EntropyLen || overlaps(spans, m[0], m[1]) || !mixedClasses(v) {
				continue
			}
			if strings.Count(v, "/") > 1 || entropy(v) < st.EntropyMin {
				continue
			}
			spans = append(spans, [2]int{m[0], m[1]})
			hits = append(hits, hit{"high-entropy-string", v, m[0]})
		}
	}
	return hits
}

func mixedClasses(v string) bool {
	var lo, up, dg bool
	for _, r := range v {
		switch {
		case r >= 'a' && r <= 'z':
			lo = true
		case r >= 'A' && r <= 'Z':
			up = true
		case r >= '0' && r <= '9':
			dg = true
		}
	}
	return lo && up && dg
}

func entropy(s string) float64 {
	freq := map[rune]int{}
	n := 0
	for _, r := range s {
		freq[r]++
		n++
	}
	var h float64
	for _, c := range freq {
		p := float64(c) / float64(n)
		h -= p * math.Log2(p)
	}
	return h
}

// redact shows a short prefix and the length, never the value. Short
// secrets reveal less so a weak password is not mostly printed.
func redact(v string) string {
	keep := 4
	if len(v) < 16 {
		keep = len(v) / 4
	}
	return v[:keep] + "**** (" + strconv.Itoa(len(v)) + " chars)"
}
