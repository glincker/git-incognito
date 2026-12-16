package bench

import (
	"math"
	"slices"
	"time"
)

const wilsonZ = 1.96

// Wilson returns the 95 percent Wilson score interval for hits of n. It is
// used instead of the normal approximation because rates sit near 0 and 1.
func Wilson(hits, n int) (lo, hi float64) {
	if n <= 0 {
		return 0, 0
	}
	p := float64(hits) / float64(n)
	nf := float64(n)
	z2 := wilsonZ * wilsonZ
	den := 1 + z2/nf
	center := (p + z2/(2*nf)) / den
	half := wilsonZ * math.Sqrt(p*(1-p)/nf+z2/(4*nf*nf)) / den
	return math.Max(0, center-half), math.Min(1, center+half)
}

func round4(x float64) float64 { return math.Round(x*1e4) / 1e4 }

// Percentile is the nearest-rank percentile of d (p in 0..1).
func Percentile(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	s := slices.Clone(d)
	slices.Sort(s)
	i := int(math.Ceil(p*float64(len(s)))) - 1
	return s[max(0, min(i, len(s)-1))]
}
