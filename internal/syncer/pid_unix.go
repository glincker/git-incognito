//go:build !windows

package syncer

import (
	"errors"
	"syscall"
)

// pidDead reports that no process has this id. EPERM means it exists.
func pidDead(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return errors.Is(err, syscall.ESRCH)
}
