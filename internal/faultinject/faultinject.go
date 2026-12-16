// Package faultinject holds named crash points. A crash point ends the process
// at once, with no deferred calls, so a test can see what a power cut or a
// kill -9 at that step leaves on disk.
//
// Points do nothing unless GITINCOGNITO_CRASHPOINT names them. Production code
// only calls Point; it never reads the variable itself.
package faultinject

import (
	"os"
	"strconv"
	"strings"
	"sync"
)

const (
	// EnvPoint names the crash point to trigger. "name" kills at the first
	// hit, "name@3" kills at the third hit.
	EnvPoint = "GITINCOGNITO_CRASHPOINT"
	// EnvLegacy is the older variable the merge journal tests used.
	EnvLegacy = "GITINCOGNITO_FAILPOINT"
	// ExitCode is what a killed process returns (128 + SIGKILL).
	ExitCode = 137
)

var (
	mu   sync.Mutex
	hits = map[string]int{}
)

// Point ends the process with ExitCode when the environment selects name.
func Point(name string) {
	want := os.Getenv(EnvPoint)
	if want == "" {
		want = os.Getenv(EnvLegacy)
	}
	if want == "" {
		return
	}
	target, nth := want, 1
	if i := strings.LastIndex(want, "@"); i >= 0 {
		if n, err := strconv.Atoi(want[i+1:]); err == nil && n > 0 {
			target, nth = want[:i], n
		}
	}
	if target != name {
		return
	}
	mu.Lock()
	hits[name]++
	n := hits[name]
	mu.Unlock()
	if n >= nth {
		os.Exit(ExitCode)
	}
}
