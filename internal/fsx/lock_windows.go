//go:build windows

package fsx

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

// The locked byte sits far past the end of the file so other processes can
// still read the owner pid (Windows locks are mandatory).
const (
	lockfileFailImmediately = 0x1
	lockfileExclusive       = 0x2
	lockOffsetHigh          = 0x7FFFFFFF
	errLockViolation        = syscall.Errno(33)
)

const ownerWritable = true

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = kernel32.NewProc("LockFileEx")
	procUnlockFileEx = kernel32.NewProc("UnlockFileEx")
)

func overlapped() *syscall.Overlapped {
	return &syscall.Overlapped{OffsetHigh: lockOffsetHigh}
}

func tryLock(f *os.File) (bool, error) {
	r, _, e := procLockFileEx.Call(f.Fd(), lockfileExclusive|lockfileFailImmediately, 0, 1, 0, uintptr(unsafe.Pointer(overlapped())))
	if r != 0 {
		return true, nil
	}
	if errors.Is(e, errLockViolation) || errors.Is(e, syscall.Errno(32)) {
		return false, nil
	}
	return false, e
}

func unlock(f *os.File) error {
	r, _, e := procUnlockFileEx.Call(f.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(overlapped())))
	if r == 0 {
		return e
	}
	return nil
}

func pidAlive(pid int) bool {
	h, err := syscall.OpenProcess(syscall.PROCESS_QUERY_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	syscall.CloseHandle(h)
	return true
}
