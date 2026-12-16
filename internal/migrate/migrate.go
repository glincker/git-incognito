// Package migrate versions the files git-incognito keeps on disk. A file from
// a newer build is refused and never rewritten. An older file is moved forward
// one step at a time, atomically, after a backup copy is written next to it.
package migrate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/glincker/git-incognito/internal/fsx"
)

// Status is where a file stands against this build.
type Status string

const (
	StatusOK      Status = "ok"
	StatusOld     Status = "old"
	StatusNewer   Status = "newer"
	StatusInvalid Status = "invalid"
)

// Step turns a file of version N into version N+1.
type Step func(data []byte) ([]byte, error)

// Format describes one persisted file kind.
type Format struct {
	Name    string
	Current int
	// Detect returns the version a file declares. 0 means "no version yet".
	Detect func(data []byte) (int, error)
	// Steps maps a version to the step that lifts it by one. A format with no
	// step for an old version is reported but not rewritten (Note says why).
	Steps map[int]Step
	Perm  os.FileMode
	Note  string
}

// Result is the outcome for one file.
type Result struct {
	Format  string `json:"format"`
	Path    string `json:"path"`
	Found   int    `json:"found"`
	Current int    `json:"current"`
	Status  Status `json:"status"`
	Action  string `json:"action,omitempty"` // migrated, skipped
	Backup  string `json:"backup,omitempty"`
	Note    string `json:"note,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Failed reports a result the command must exit non-zero for.
func (r Result) Failed() bool {
	return r.Status == StatusNewer || r.Status == StatusInvalid || r.Error != ""
}

// Check reads a file and compares its version. It never writes.
func Check(f Format, path string) Result {
	r := Result{Format: f.Name, Path: path, Current: f.Current}
	data, err := os.ReadFile(path)
	if err != nil {
		r.Status, r.Error = StatusInvalid, err.Error()
		return r
	}
	return classify(f, r, data)
}

func classify(f Format, r Result, data []byte) Result {
	v, err := f.Detect(data)
	if err != nil {
		r.Status, r.Error = StatusInvalid, err.Error()
		return r
	}
	r.Found = v
	switch {
	case v > f.Current:
		r.Status = StatusNewer
		r.Note = fmt.Sprintf("written by a newer git-incognito (format %d, this build reads %d); upgrade, file left untouched", v, f.Current)
	case v < f.Current:
		r.Status = StatusOld
		r.Note = f.Note
	default:
		r.Status = StatusOK
	}
	return r
}

// Apply migrates one file forward. Newer or unreadable files are not touched.
func Apply(ctx context.Context, f Format, path string) Result {
	r := Check(f, path)
	if r.Status != StatusOld {
		return r
	}
	if len(f.Steps) == 0 {
		r.Action = "skipped"
		return r
	}
	err := fsx.WithLock(ctx, path+".migrate.lock", func() error {
		// Re-read under the lock: another process may have migrated already.
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		r = classify(f, Result{Format: f.Name, Path: path, Current: f.Current}, data)
		if r.Status != StatusOld {
			return nil
		}
		from, cur := r.Found, data
		for v := from; v < f.Current; v++ {
			step, ok := f.Steps[v]
			if !ok {
				return fmt.Errorf("no migration from %s format %d", f.Name, v)
			}
			if cur, err = step(cur); err != nil {
				return fmt.Errorf("migrate %s from format %d: %w", f.Name, v, err)
			}
		}
		if got, err := f.Detect(cur); err != nil || got != f.Current {
			return fmt.Errorf("migrated %s does not read back as format %d", f.Name, f.Current)
		}
		bak, err := backup(path, from, data)
		if err != nil {
			return err
		}
		if err := fsx.WriteFileAtomic(path, cur, perm(f, path)); err != nil {
			return err
		}
		r.Backup, r.Action, r.Status, r.Found, r.Note = bak, "migrated", StatusOK, f.Current, ""
		return nil
	})
	if err != nil {
		r.Error = err.Error()
	}
	return r
}

func perm(f Format, path string) os.FileMode {
	if fi, err := os.Stat(path); err == nil {
		return fi.Mode().Perm()
	}
	if f.Perm != 0 {
		return f.Perm
	}
	return 0o600
}

// backup keeps the old bytes at <path>.bak-v<N>, or a numbered variant when
// that name is taken. Backups are 0600 because notes paths can be private.
func backup(path string, ver int, data []byte) (string, error) {
	base := path + ".bak-v" + strconv.Itoa(ver)
	for i := 0; i < 100; i++ {
		name := base
		if i > 0 {
			name = base + "." + strconv.Itoa(i)
		}
		err := fsx.WriteFileExcl(name, data, 0o600)
		if err == nil {
			return name, nil
		}
		if !fsx.IsExist(err) {
			return "", err
		}
	}
	return "", errors.New("too many backups next to " + filepath.Base(path))
}
