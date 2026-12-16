//go:build js

package fsx

import "os"

// The browser build has no real file system. These stubs only let the package
// compile for the WASM playground, which never takes a lock or writes a file.

const ownerWritable = false

func syncDir(string) error           { return nil }
func replace(from, to string) error  { return os.Rename(from, to) }
func chmodIgnorable(error) bool      { return true }
func tryLock(*os.File) (bool, error) { return true, nil }
func unlock(*os.File) error          { return nil }
func pidAlive(int) bool              { return false }
