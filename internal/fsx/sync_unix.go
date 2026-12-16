//go:build unix

package fsx

import (
	"errors"
	"os"
	"syscall"
)

// syncDir makes the rename durable. Some filesystems refuse to sync a
// directory; that is not worth failing a write that already landed.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Sync(); err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTSUP) {
		return err
	}
	return nil
}

func replace(from, to string) error { return os.Rename(from, to) }

func chmodIgnorable(error) bool { return false }
