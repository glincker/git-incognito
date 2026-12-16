//go:build windows

package fsx

import (
	"os"
	"time"
)

// Windows cannot sync a directory handle, so this is a no-op.
func syncDir(string) error { return nil }

// replace retries briefly: antivirus and indexers hold files open for a few
// milliseconds, which makes MoveFileEx fail with a sharing violation.
func replace(from, to string) error {
	var err error
	for i := 0; i < 5; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return err
}

// Chmod on Windows only toggles the read-only bit and can fail on odd mounts.
func chmodIgnorable(error) bool { return true }
