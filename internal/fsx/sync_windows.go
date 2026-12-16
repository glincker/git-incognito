//go:build windows

package fsx

import (
	"os"
	"time"
)

// Windows cannot sync a directory handle, so this is a no-op.
func syncDir(string) error { return nil }

// replace retries with backoff: antivirus, indexers and other writers hold the
// target for a few milliseconds, which makes MoveFileEx fail.
func replace(from, to string) error {
	var err error
	deadline := time.Now().Add(3 * time.Second)
	for wait := 5 * time.Millisecond; ; {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return err
		}
		// Concurrent writers to one target fail with "Access is denied" while
		// another rename is in flight, so back off and try again.
		time.Sleep(wait)
		if wait < 80*time.Millisecond {
			wait *= 2
		}
	}
}

// Chmod on Windows only toggles the read-only bit and can fail on odd mounts.
func chmodIgnorable(error) bool { return true }
