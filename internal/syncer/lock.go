package syncer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/glincker/git-incognito/internal/envvar"
)

// ErrLocked means another sync on this machine held the lock past the wait.
var ErrLocked = errors.New("another sync is running for this project")

func envSecs(name string, def int) time.Duration {
	if v := envvar.Get(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return time.Duration(n) * time.Second
		}
	}
	return time.Duration(def) * time.Second
}

// LockWaitFromEnv is how long to wait for a held lock. Default 10 seconds.
func LockWaitFromEnv() time.Duration { return envSecs("GITINCOGNITO_SYNC_LOCK_WAIT_SECS", 10) }

// LockStaleFromEnv is the age after which a lock file is treated as left
// behind by a crashed run. Default 300 seconds.
func LockStaleFromEnv() time.Duration { return envSecs("GITINCOGNITO_SYNC_LOCK_STALE_SECS", 300) }

// acquire takes the per-project lock and returns its release function.
func acquire(home, name string) (func(), error) {
	path := filepath.Join(home, "state", name+".lock")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(LockWaitFromEnv())
	stale := LockStaleFromEnv()
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
			_ = f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if st, e := os.Stat(path); e == nil && (time.Since(st.ModTime()) > stale || ownerDead(path)) {
			_ = os.Remove(path)
			continue
		}
		if !time.Now().Before(deadline) {
			return nil, ErrLocked
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// ownerDead reports a lock file whose recorded process no longer exists, so a
// crashed run does not block the next sync until the stale age passes.
func ownerDead(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return err == nil && pidDead(pid)
}
