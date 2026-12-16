package guard

import (
	"encoding/binary"
)

// Winnowing (Schleimer, Wilkerson, Aiken) picks a position-independent sample
// of k-gram hashes: in every window of Win consecutive k-grams it keeps the
// smallest hash. Any text shared by two files that is at least Win+K-1 bytes
// long (after normalisation) yields at least one common fingerprint, whatever
// the chunk boundaries are. That catches short excerpts and copies where a few
// words were swapped, which the content-defined chunks can miss.

// Environment variables and defaults for the winnow pass.
const (
	EnvWinnowK      = "GITINCOGNITO_GUARD_WINNOW_K"
	EnvWinnowWindow = "GITINCOGNITO_GUARD_WINNOW_WINDOW"

	DefWinnowK      = 96
	DefWinnowWindow = 32
)

// WinnowVersion is stored in Params.Winnow. An index built without it, or with
// another version, is stale and is rebuilt (see Index.WinnowStale).
const WinnowVersion = 1

const winnowSalt = 3

// winnowBase is the multiplier of the polynomial rolling hash.
const winnowBase = 0x100000001B3

// mix is the splitmix64 finaliser, so the minimum of a window is not biased
// by the low entropy of a polynomial hash over text.
func mix(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// winnowTags returns the distinct selected fingerprints of data. data should
// already be normalised. Text shorter than k bytes yields nothing.
func winnowTags(p Params, key, data []byte) []uint64 {
	k, w := p.WinK, p.Win
	if k < 1 || w < 1 || len(data) < k {
		return nil
	}
	n := len(data) - k + 1
	hs := make([]uint64, n)
	var pow uint64 = 1
	for i := 1; i < k; i++ {
		pow *= winnowBase
	}
	var h uint64
	for i := 0; i < k; i++ {
		h = h*winnowBase + uint64(data[i]) + 1
	}
	hs[0] = mix(h)
	for i := 1; i < n; i++ {
		h = (h-(uint64(data[i-1])+1)*pow)*winnowBase + uint64(data[i+k-1]) + 1
		hs[i] = mix(h)
	}
	if w > n {
		w = n
	}
	seen := map[uint64]struct{}{}
	var out []uint64
	last := -1
	// dq holds indexes whose hashes rise from front to back, so the front is
	// the rightmost minimum of the current window.
	dq := make([]int, 0, w)
	for i := 0; i < n; i++ {
		for len(dq) > 0 && hs[dq[len(dq)-1]] >= hs[i] {
			dq = dq[:len(dq)-1]
		}
		dq = append(dq, i)
		if dq[0] <= i-w {
			dq = dq[1:]
		}
		if i < w-1 {
			continue
		}
		m := dq[0]
		if m == last {
			continue
		}
		last = m
		if _, ok := seen[hs[m]]; ok {
			continue
		}
		seen[hs[m]] = struct{}{}
		if len(key) > 0 {
			var b [9]byte
			b[0] = winnowSalt
			binary.BigEndian.PutUint64(b[1:], hs[m])
			out = append(out, keyedTag(key, b[:]))
		} else {
			out = append(out, mix(hs[m]^winnowSalt))
		}
	}
	return out
}

// WinnowStale reports an index built before the winnow pass or with another
// version of it, while the current settings want one.
func (ix *Index) WinnowStale() bool {
	return ix.Params.Winnow != winnowWanted(ParamsFromEnv())
}

func winnowWanted(p Params) int {
	if p.Win > 0 {
		return WinnowVersion
	}
	return 0
}
