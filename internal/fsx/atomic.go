// Package fsx holds the small durable-file helpers every writer shares:
// atomic replace, exclusive create and a cross-process file lock.
package fsx

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/glincker/git-incognito/internal/faultinject"
)

// failpoint is a test hook. It is called at named steps of a write and may
// return an error (or exit the process) to simulate a crash at that step.
var failpoint func(step string) error

func hit(step string) error {
	faultinject.Point("fsx." + step)
	if failpoint == nil {
		return nil
	}
	return failpoint(step)
}

// WriteFileAtomic replaces path with data so a reader, or a crash, sees either
// the whole old file or the whole new one. The temp file lives in the same
// directory, is synced before the rename, and the directory is synced after.
// perm is applied exactly (no umask). A symlink at path is replaced by the
// new file, never followed.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) (err error) {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(name)
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = hit("after-temp-write"); err != nil {
		return err
	}
	if err = tmp.Chmod(perm); err != nil && !chmodIgnorable(err) {
		return err
	}
	err = nil
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = hit("before-rename"); err != nil {
		return err
	}
	if err = replace(name, path); err != nil {
		return err
	}
	if err = hit("after-rename"); err != nil {
		return err
	}
	return syncDir(dir)
}

// WriteFileExcl creates path with data and fails with os.ErrExist when it is
// already there. Callers that need "exactly one creator" must also hold a Lock,
// since a crash can leave a short file behind.
func WriteFileExcl(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(path)
		return werr
	}
	return syncDir(filepath.Dir(path))
}

// IsExist reports whether err means the file already exists.
func IsExist(err error) bool { return errors.Is(err, os.ErrExist) }
