//go:build windows

package syncer

// pidDead is conservative on Windows: the age based stale rule still applies.
func pidDead(int) bool { return false }
