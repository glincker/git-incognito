// Package guard stops private notes from reaching a public remote.
//
// Stage one is path rules. Stage two is content fingerprints: notes are cut
// into content-defined chunks with a gear rolling hash, so an edit only moves
// the chunk boundaries next to it and a renamed or lightly edited copy of a
// note still shares most chunks with the original. Each chunk is reduced to a
// 64-bit FNV-1a value, which is the first 8 bytes of a stable fast hash and
// cannot be turned back into text. The gear hash only sees the last 64 bytes,
// so the minimum chunk size must stay at 64 or more for boundaries to resync.
//
// A keyed index replaces the FNV value by an HMAC tag (see keyedTag).
//
// Every tunable is read from the environment (see the Env* constants).
package guard

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"math"
	"strconv"

	"github.com/glincker/git-incognito/internal/envvar"
)

// Environment variables and their defaults.
const (
	EnvChunkAvg     = "GITINCOGNITO_GUARD_CHUNK_AVG"
	EnvChunkMin     = "GITINCOGNITO_GUARD_CHUNK_MIN"
	EnvChunkMax     = "GITINCOGNITO_GUARD_CHUNK_MAX"
	EnvSkipBelow    = "GITINCOGNITO_GUARD_SKIP_BELOW"
	EnvMaxFileKB    = "GITINCOGNITO_GUARD_MAX_FILE_KB"
	EnvMinMatches   = "GITINCOGNITO_GUARD_MIN_MATCHES"
	EnvMinPercent   = "GITINCOGNITO_GUARD_MIN_PERCENT"
	EnvAllowMissing = "GITINCOGNITO_GUARD_ALLOW_MISSING"
	EnvNormalize    = "GITINCOGNITO_GUARD_NORMALIZE"
	EnvChunkAvg2    = "GITINCOGNITO_GUARD_CHUNK_AVG2"

	DefChunkAvg   = 256
	DefChunkMin   = 64
	DefChunkMax   = 1024
	DefSkipBelow  = 48
	DefMaxFileKB  = 1024
	DefMinMatches = 2
	DefMinPercent = 50
	DefChunkAvg2  = 96
)

// Params shape the chunker. They are stored in the index so a check always
// chunks the same way the index was built.
type Params struct {
	Avg       int `json:"avg"`
	Min       int `json:"min"`
	Max       int `json:"max"`
	SkipBelow int `json:"skip_below"`
	MaxFileKB int `json:"max_file_kb"`
	// Norm is the normalisation version applied before chunking, 0 for raw bytes.
	Norm int `json:"norm,omitempty"`
	// Avg2 is the average size of a second, smaller chunk pass for short
	// excerpts, 0 for off.
	Avg2 int `json:"avg2,omitempty"`
	// Win is the winnowing window and WinK the k-gram length in bytes of the
	// normalised text, Win 0 for off. Winnow is the version of that pass.
	Win    int `json:"win,omitempty"`
	WinK   int `json:"win_k,omitempty"`
	Winnow int `json:"winnow,omitempty"`
}

// Thresholds decide when matching chunks count as a leak.
type Thresholds struct {
	MinMatches int
	MinPercent int
}

func envInt(name string, def int) int {
	if v := envvar.Get(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return def
}

// ParamsFromEnv reads chunk parameters and repairs impossible combinations.
func ParamsFromEnv() Params {
	p := Params{
		Avg:       envInt(EnvChunkAvg, DefChunkAvg),
		Min:       envInt(EnvChunkMin, DefChunkMin),
		Max:       envInt(EnvChunkMax, DefChunkMax),
		SkipBelow: envInt(EnvSkipBelow, DefSkipBelow),
		MaxFileKB: envInt(EnvMaxFileKB, DefMaxFileKB),
		Avg2:      envInt(EnvChunkAvg2, DefChunkAvg2),
		Win:       envInt(EnvWinnowWindow, DefWinnowWindow),
		WinK:      envInt(EnvWinnowK, DefWinnowK),
	}
	if envvar.Get(EnvNormalize) != "0" {
		p.Norm = NormVersion
	}
	p = p.normalized()
	p.Winnow = winnowWanted(p)
	return p
}

func (p Params) normalized() Params {
	if p.Avg < 16 {
		p.Avg = 16
	}
	if p.Min < 1 || p.Min >= p.Avg {
		p.Min = p.Avg / 4
	}
	if p.Max <= p.Avg {
		p.Max = p.Avg * 4
	}
	if p.Avg2 > 0 && p.Avg2 < minGear+32 {
		p.Avg2 = minGear + 32
	}
	if p.Win < 0 || p.WinK < 1 {
		p.Win = 0
	}
	return p
}

// minGear is the smallest chunk that lets the gear hash resync (see above).
const minGear = 64

func ThresholdsFromEnv() Thresholds {
	return Thresholds{
		MinMatches: envInt(EnvMinMatches, DefMinMatches),
		MinPercent: envInt(EnvMinPercent, DefMinPercent),
	}
}

// gear maps each byte to a pseudo-random word, derived with splitmix64 so the
// table is the same on every build.
var gear = func() (t [256]uint64) {
	x := uint64(0x9E3779B97F4A7C15)
	for i := range t {
		x += 0x9E3779B97F4A7C15
		z := x
		z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
		z = (z ^ (z >> 27)) * 0x94D049BB133111EB
		t[i] = z ^ (z >> 31)
	}
	return
}()

// tagDomain separates keyed chunk tags from any other use of the key.
const tagDomain = "gi-chunk-v1"

// keyedTag is the first 8 bytes of HMAC-SHA256(key, domain || chunk). Without
// the key a stolen index cannot be used to confirm guesses of note text.
func keyedTag(key, b []byte) uint64 {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(tagDomain))
	m.Write(b)
	return binary.BigEndian.Uint64(m.Sum(nil)[:8])
}

func fnv64(b []byte) uint64 {
	h := uint64(14695981039346656037)
	for _, c := range b {
		h ^= uint64(c)
		h *= 1099511628211
	}
	return h
}

// Chunks returns the fingerprint of every chunk at least SkipBelow bytes long.
// Text is normalised first (when Params.Norm is set), so a CRLF, re-cased or
// reflowed copy of a note still matches.
func Chunks(p Params, data []byte) []uint64 { return KeyedChunks(p, nil, data) }

// KeyedChunks is Chunks with HMAC tags when key is not empty. The second pass
// (Avg2) tags are salted so they never collide with first pass tags.
func KeyedChunks(p Params, key, data []byte) []uint64 {
	p = p.normalized()
	if p.Norm > 0 {
		data = Normalize(data)
	} else {
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}
	out := chunkPass(p, key, data, p.Avg, p.Min, 0)
	if p.Avg2 > 0 {
		out = append(out, chunkPass(p, key, data, p.Avg2, minGear, 2)...)
	}
	if p.Win > 0 {
		out = append(out, winnowTags(p, key, data)...)
	}
	return out
}

func chunkPass(p Params, key, data []byte, avg, minSize int, salt byte) []uint64 {
	bits := int(math.Round(math.Log2(float64(avg - minSize))))
	if bits < 1 {
		bits = 1
	}
	mask := ((uint64(1) << bits) - 1) << (64 - bits)
	maxSize := max(p.Max, avg*4)
	var out []uint64
	emit := func(c []byte) {
		if len(c) < p.SkipBelow || len(c) == 0 {
			return
		}
		if salt != 0 {
			c = append([]byte{salt}, c...)
		}
		if len(key) > 0 {
			out = append(out, keyedTag(key, c))
		} else {
			out = append(out, fnv64(c))
		}
	}
	start := 0
	var h uint64
	for i, b := range data {
		h = h<<1 + gear[b]
		n := i - start + 1
		if (n >= minSize && h&mask == 0) || n >= maxSize {
			emit(data[start : i+1])
			start, h = i+1, 0
		}
	}
	if start < len(data) {
		emit(data[start:])
	}
	return out
}
