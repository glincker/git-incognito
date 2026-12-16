package fsx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// DefaultLockTimeout bounds Lock when the context has no deadline of its own.
const DefaultLockTimeout = 10 * time.Second

// LockedError is returned when the lock stayed busy until the timeout.
type LockedError struct {
	Path     string
	OwnerPID int  // 0 when unknown
	Alive    bool // the recorded owner is still running
}

func (e *LockedError) Error() string {
	switch {
	case e.OwnerPID > 0 && e.Alive:
		return fmt.Sprintf("%s is locked by running process %d", e.Path, e.OwnerPID)
	case e.OwnerPID > 0:
		return fmt.Sprintf("%s is busy (last recorded owner %d is not running; another process may hold it)", e.Path, e.OwnerPID)
	}
	return fmt.Sprintf("%s is locked by another process", e.Path)
}

// Unwrap lets callers match errors.Is(err, context.DeadlineExceeded).
func (e *LockedError) Unwrap() error { return context.DeadlineExceeded }

// Lock is a held cross-process lock. The kernel drops it when the process
// dies, so a crashed owner never blocks anyone. The lock file itself stays on
// disk on purpose: deleting it would let two processes lock different inodes.
type Lock struct {
	f    *os.File
	path string
}

// Acquire takes an exclusive lock on path, creating the file (0600) if needed.
// It waits until ctx ends, or DefaultLockTimeout when ctx has no deadline.
// A live owner is never displaced: the lock is only ever granted by the kernel.
func Acquire(ctx context.Context, path string) (*Lock, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultLockTimeout)
		defer cancel()
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	wait := 2 * time.Millisecond
	for {
		ok, err := tryLock(f)
		if err != nil {
			f.Close()
			return nil, err
		}
		if ok {
			l := &Lock{f: f, path: path}
			l.recordOwner()
			return l, nil
		}
		select {
		case <-ctx.Done():
			pid := readOwner(path)
			f.Close()
			if errors.Is(ctx.Err(), context.Canceled) {
				return nil, ctx.Err()
			}
			return nil, &LockedError{Path: path, OwnerPID: pid, Alive: pid > 0 && pidAlive(pid)}
		case <-time.After(wait):
		}
		if wait < 50*time.Millisecond {
			wait *= 2
		}
	}
}

// Unlock releases the lock. It is safe to call twice.
func (l *Lock) Unlock() error {
	if l == nil || l.f == nil {
		return nil
	}
	f := l.f
	l.f = nil
	uerr := unlock(f)
	if cerr := f.Close(); uerr == nil {
		uerr = cerr
	}
	return uerr
}

// WithLock runs fn while holding the lock at path.
func WithLock(ctx context.Context, path string, fn func() error) error {
	l, err := Acquire(ctx, path)
	if err != nil {
		return err
	}
	defer l.Unlock()
	return fn()
}

// recordOwner writes our pid for diagnostics only. It never decides ownership.
func (l *Lock) recordOwner() {
	if ownerWritable {
		_ = l.f.Truncate(0)
		_, _ = l.f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	}
}

func readOwner(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
