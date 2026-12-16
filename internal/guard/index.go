package guard

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

const IndexSchema = 1

// Index holds chunk fingerprints of a project's private notes. It lives in the
// state dir, outside the repo and outside the notes, and stores hashes only.
type Index struct {
	Schema int      `json:"schema"`
	Params Params   `json:"params"`
	Digest string   `json:"digest"`
	Built  string   `json:"built"`
	Hashes []string `json:"hashes"`

	set map[uint64]struct{}
}

func IndexPath(home, name string) string { return filepath.Join(home, "guard", name+".json") }

func (ix *Index) has(h uint64) bool { _, ok := ix.set[h]; return ok }

func (ix *Index) load() {
	ix.set = make(map[uint64]struct{}, len(ix.Hashes))
	for _, s := range ix.Hashes {
		if v, err := strconv.ParseUint(s, 16, 64); err == nil {
			ix.set[v] = struct{}{}
		}
	}
}

// Len is the number of distinct fingerprints.
func (ix *Index) Len() int { return len(ix.set) }

type noteFile struct {
	rel  string
	path string
	size int64
	mod  int64
}

// listNotes returns regular files only: no symlinks, no .git, no huge files.
func listNotes(dir string, p Params) []noteFile {
	var out []noteFile
	limit := int64(p.MaxFileKB) * 1024
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.Type().IsRegular() {
			return nil
		}
		fi, err := d.Info()
		if err != nil || fi.Size() > limit {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		out = append(out, noteFile{filepath.ToSlash(rel), path, fi.Size(), fi.ModTime().UnixNano()})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out
}

// NotesDigest changes whenever a note or a chunk parameter changes, so a
// matching digest means the index needs no rebuild.
func NotesDigest(dir string, p Params) string {
	h := sha256.New()
	fmt.Fprintf(h, "%d/%d/%d/%d/%d\n", p.Avg, p.Min, p.Max, p.SkipBelow, p.MaxFileKB)
	for _, f := range listNotes(dir, p) {
		fmt.Fprintf(h, "%s\x00%d\x00%d\n", f.rel, f.size, f.mod)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func looksBinary(b []byte) bool {
	n := min(len(b), 8000)
	for _, c := range b[:n] {
		if c == 0 {
			return true
		}
	}
	return false
}

// Build chunks every note. A chunk found in more than one file is boilerplate
// (licence headers, templates) and is dropped so it cannot flag public files.
func Build(notesDir string, p Params) *Index {
	p = p.normalized()
	files := map[uint64]int{}
	for _, f := range listNotes(notesDir, p) {
		b, err := os.ReadFile(f.path)
		if err != nil || looksBinary(b) {
			continue
		}
		seen := map[uint64]bool{}
		for _, h := range Chunks(p, b) {
			if !seen[h] {
				seen[h] = true
				files[h]++
			}
		}
	}
	ix := &Index{Schema: IndexSchema, Params: p, Digest: NotesDigest(notesDir, p), Built: time.Now().UTC().Format(time.RFC3339)}
	for h, n := range files {
		if n == 1 {
			ix.Hashes = append(ix.Hashes, strconv.FormatUint(h, 16))
		}
	}
	sort.Strings(ix.Hashes)
	ix.load()
	return ix
}

func (ix *Index) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(ix)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".idx-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// LoadIndex returns (nil, nil) when no index exists yet.
func LoadIndex(path string) (*Index, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ix Index
	if err := json.Unmarshal(b, &ix); err != nil || ix.Schema != IndexSchema {
		return nil, nil
	}
	ix.load()
	return &ix, nil
}

// Index states reported by doctor and check.
const (
	StateMissing = "missing"
	StateStale   = "stale"
	StateFresh   = "fresh"
)

// State compares the stored index with the notes as they are now.
func State(indexPath, notesDir string) string {
	ix, _ := LoadIndex(indexPath)
	if ix == nil {
		return StateMissing
	}
	if ix.Digest != NotesDigest(notesDir, ParamsFromEnv()) {
		return StateStale
	}
	return StateFresh
}

// Refresh rebuilds the index only when the notes or parameters changed.
// It reports whether it wrote a new file.
func Refresh(indexPath, notesDir string) (*Index, bool, error) {
	p := ParamsFromEnv()
	if ix, _ := LoadIndex(indexPath); ix != nil && ix.Digest == NotesDigest(notesDir, p) {
		return ix, false, nil
	}
	ix := Build(notesDir, p)
	return ix, true, ix.Save(indexPath)
}
