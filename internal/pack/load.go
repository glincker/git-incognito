package pack

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/glincker/git-incognito/internal/git"
)

// Stats reports what loading saw, including files it refused to read.
type Stats struct {
	Files   int
	Skipped []Dropped
	Canary  int
}

var textExt = map[string]bool{".md": true, ".markdown": true, ".txt": true, ".text": true}

func isHiddenGit(name string) bool { return strings.HasPrefix(strings.ToLower(name), ".git") }

// Load reads the text notes under root into sections. It never leaves root:
// symlinks (files or folders) are refused, git internals are skipped, and each
// file is re-checked after opening so a swap cannot redirect the read.
func (c Config) Load(root string) ([]Section, Stats, error) {
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, Stats{}, errors.New("notes folder not found")
	}
	if fi, err := os.Stat(real); err != nil || !fi.IsDir() {
		return nil, Stats{}, errors.New("notes folder is not a directory")
	}
	times := c.fileTimes(real)
	var st Stats
	var secs []Section
	_ = filepath.WalkDir(real, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != real && isHiddenGit(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(real, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.Type()&fs.ModeSymlink != 0 {
			st.Skipped = append(st.Skipped, Dropped{Label: rel, Reason: "symlink refused"})
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !textExt[strings.ToLower(filepath.Ext(p))] {
			return nil
		}
		if st.Files >= c.MaxFiles {
			return filepath.SkipAll
		}
		content, why := readRegular(p, c.MaxFileBytes)
		if why != "" {
			st.Skipped = append(st.Skipped, Dropped{Label: rel, Reason: why})
			return nil
		}
		st.Files++
		fsecs, meta := c.Split(rel, content)
		st.Canary += meta.Canaries
		if meta.Private {
			st.Skipped = append(st.Skipped, Dropped{Label: rel, Reason: "private: never"})
			return nil
		}
		mt := times[rel]
		if mt == 0 {
			if fi, err := d.Info(); err == nil {
				mt = fi.ModTime().Unix()
			}
		}
		pin := c.pinnedPath(rel)
		for i := range fsecs {
			fsecs[i].Mtime = mt
			fsecs[i].Pinned = fsecs[i].Pinned || pin
		}
		secs = append(secs, fsecs...)
		return nil
	})
	return secs, st, nil
}

func (c Config) pinnedPath(rel string) bool {
	for _, d := range c.PinDirs {
		if strings.HasPrefix(rel, d) {
			return true
		}
	}
	return false
}

// readRegular opens p, confirms it is the same regular file Lstat saw, and reads it within max bytes.
func readRegular(p string, max int) (string, string) {
	li, err := os.Lstat(p)
	if err != nil || !li.Mode().IsRegular() {
		return "", "not a regular file"
	}
	if li.Size() > int64(max) {
		return "", "too large"
	}
	f, err := os.Open(p)
	if err != nil {
		return "", "unreadable"
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !os.SameFile(li, fi) {
		return "", "changed while reading"
	}
	buf := make([]byte, max+1)
	n, _ := readFull(f, buf)
	if n > max {
		return "", "too large"
	}
	if b := buf[:n]; !utf8.Valid(b) || strings.IndexByte(string(b), 0) >= 0 {
		return "", "binary"
	}
	return string(buf[:n]), ""
}

func readFull(f *os.File, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		m, err := f.Read(buf[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// fileTimes maps note paths to their latest commit time in the notes worktree.
// A notes folder that is not a git worktree just yields no times.
func (c Config) fileTimes(root string) map[string]int64 {
	out := map[string]int64{}
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return out
	}
	log, err := git.Run(root, "-c", "core.quotepath=off", "log", "--format=@%ct", "--name-only", "-n", strconv.Itoa(c.GitLogCommits))
	if err != nil {
		return out
	}
	var ts int64
	for _, l := range strings.Split(log, "\n") {
		switch {
		case l == "":
		case l[0] == '@':
			ts, _ = strconv.ParseInt(l[1:], 10, 64)
		default:
			if _, seen := out[l]; !seen {
				out[l] = ts
			}
		}
	}
	return out
}

// Build loads the notes under root and packs them for the task.
func (c Config) Build(root, task string, budget int, explain bool) (Result, Stats, error) {
	if len(task) > c.MaxTaskBytes {
		task = strings.ToValidUTF8(task[:c.MaxTaskBytes], "")
	}
	secs, st, err := c.Load(root)
	if err != nil {
		return Result{}, st, err
	}
	res := NewIndex(c, secs).Pack(task, budget, explain)
	if explain {
		for _, d := range st.Skipped {
			res.Dropped = append(res.Dropped, Dropped{Label: d.Label, Reason: d.Reason})
		}
	}
	return res, st, nil
}
