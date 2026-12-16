//go:build !unix

package audit

import (
	"errors"
	"os"
	"time"
)

// lock uses an exclusive-create lock file where flock is not available.
// A lock older than 30 seconds is treated as left over by a crash.
func lock(path string) (func(), error) {
	deadline := time.Now().Add(10 * time.Second)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if st, serr := os.Stat(path); serr == nil && time.Since(st.ModTime()) > 30*time.Second {
			_ = os.Remove(path)
			continue
		}
		if time.Now().After(deadline) {
			return nil, errors.New("audit log is locked by another process")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
