package fsx

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// SignalContext returns a context that ends on Ctrl-C or SIGTERM. Code that
// waits on a lock or runs git under it stops cleanly instead of being killed
// in the middle of a write. Call the returned func to restore default handling.
func SignalContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
}
