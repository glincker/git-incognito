//go:build unix

package fsx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestSignalContextEndsOnSIGTERM(t *testing.T) {
	ctx, stop := SignalContext(context.Background())
	defer stop()
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("context did not end on SIGTERM")
	}
}

func TestLockWaitStopsOnSignal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	held, err := Acquire(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Unlock()
	ctx, stop := SignalContext(context.Background())
	defer stop()
	res := make(chan error, 1)
	go func() { _, err := Acquire(ctx, path); res <- err }()
	time.Sleep(50 * time.Millisecond)
	_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
	select {
	case err := <-res:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a waiting lock must stop on a signal")
	}
	if b, _ := os.ReadFile(path); len(b) == 0 {
		t.Fatal("the holder's owner record must be untouched")
	}
}
