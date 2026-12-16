package guard

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/glincker/git-incognito/internal/fsx"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/faultinject"
)

const IndexSchema = 1

// IndexVersion changes when the fingerprinting pipeline changes. An index with
// another version is ignored and rebuilt by Refresh without any user action.
const IndexVersion = 2

// Index holds chunk fingerprints of a project's private notes. It lives in the
// state dir, outside the repo and outside the notes, and stores hashes only.
type Index struct {
	Schema  int      `json:"schema"`
	Version int      `json:"version,omitempty"`
	Params  Params   `json:"params"`
	Digest  string   `json:"digest"`
	Built   string   `json:"built"`
	Hashes  []string `json:"hashes"`
	Keyed   bool     `json:"keyed,omitempty"`

	set map[uint64]struct{}
	key []byte
}

// EnvKeyed turns keyed tags on (default) or off for indexes built by refresh.
const EnvKeyed = "GITINCOGNITO_GUARD_KEYED"

// KeyPath is the per-project secret next to the index, never in the repo or
// the notes store.
func KeyPath(indexPath string) string { return strings.TrimSuffix(indexPath, ".json") + ".key" }

// LoadKey reads the project key, creating it when missing or when rotate is set.
// Creation runs under a lock and an exclusive create, so two first runs cannot
// each make a key and leave the index built with the one that lost.
func LoadKey(path string, rotate bool) ([]byte, error) {
	if !rotate {
		if k, ok := readKey(path); ok {
			return k, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	var key []byte
	ctx, stop := fsx.SignalContext(context.Background())
	defer stop()
	err := fsx.WithLock(ctx, path+".lock", func() error {
		if !rotate {
			if k, ok := readKey(path); ok {
				key = k
				return nil
			}
		}
		k := make([]byte, 32)
		if _, err := rand.Read(k); err != nil {
			return err
		}
		body := []byte(hex.EncodeToString(k) + "\n")
		_, statErr := os.Lstat(path)
		var err error
		if rotate || statErr == nil {
			// Rotating, or replacing a damaged key: swap the whole file at once.
			err = fsx.WriteFileAtomic(path, body, 0o600)
		} else {
			err = fsx.WriteFileExcl(path, body, 0o600)
		}
		if err != nil {
			return err
		}
		key = k
		return nil
	})
	if err != nil {
		return nil, err
	}
	return key, nil
}

func readKey(path string) ([]byte, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	k, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(k) != 32 {
		return nil, false
	}
	return k, true
}

// Tags fingerprints text the way this index was built.
func (ix *Index) Tags(data []byte) []uint64 { return KeyedChunks(ix.Params, ix.key, data) }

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

// NormStale reports an index built with another normalisation version. Its
// tags would not match text normalised today, so it must be rebuilt.
func (ix *Index) NormStale() bool { return ix.Params.Norm != 0 && ix.Params.Norm != NormVersion }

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
	fmt.Fprintf(h, "%d/%d/%d/%d/%d/%d/%d\n", p.Avg, p.Min, p.Max, p.SkipBelow, p.MaxFileKB, p.Norm, p.Avg2)
	if p.Win > 0 {
		fmt.Fprintf(h, "w%d/%d/%d\n", p.Win, p.WinK, p.Winnow)
	}
	for _, f := range listNotes(dir, p) {
		fmt.Fprintf(h, "%s\x00%d\x00%d\n", f.rel, f.size, f.mod)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func looksBinary(b []byte) bool {
	b = DecodeText(b)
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
func Build(notesDir string, p Params) *Index { return BuildKeyed(notesDir, p, nil) }

// BuildKeyed is Build with HMAC tags when key is not empty.
func BuildKeyed(notesDir string, p Params, key []byte) *Index {
	p = p.normalized()
	files := map[uint64]int{}
	for _, f := range listNotes(notesDir, p) {
		b, err := os.ReadFile(f.path)
		if err != nil || looksBinary(b) {
			continue
		}
		seen := map[uint64]bool{}
		for _, h := range KeyedChunks(p, key, b) {
			if !seen[h] {
				seen[h] = true
				files[h]++
			}
		}
	}
	ix := &Index{Schema: IndexSchema, Version: IndexVersion, Params: p, Digest: NotesDigest(notesDir, p), Built: time.Now().UTC().Format(time.RFC3339), Keyed: len(key) > 0, key: key}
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
	return fsx.WriteFileAtomic(path, b, 0o600)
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
	if err := json.Unmarshal(b, &ix); err != nil || ix.Schema != IndexSchema || ix.Version != IndexVersion {
		return nil, nil
	}
	if ix.Keyed {
		k, err := os.ReadFile(KeyPath(path))
		if err != nil {
			return nil, nil
		}
		if ix.key, err = hex.DecodeString(strings.TrimSpace(string(k))); err != nil || len(ix.key) != 32 {
			return nil, nil
		}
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
		if _, err := os.Stat(indexPath); err == nil {
			return StateStale
		}
		return StateMissing
	}
	if ix.Digest != NotesDigest(notesDir, ParamsFromEnv()) || ix.NormStale() || ix.WinnowStale() {
		return StateStale
	}
	return StateFresh
}

func wantKeyed() bool { return envvar.Get(EnvKeyed) != "0" }

// Refresh rebuilds the index when the notes or parameters changed, or when an
// older unkeyed index should become keyed (the migration is automatic).
// It reports whether it wrote a new file.
func Refresh(indexPath, notesDir string) (*Index, bool, error) {
	fresh := func() *Index {
		p := ParamsFromEnv()
		if ix, _ := LoadIndex(indexPath); ix != nil && ix.Digest == NotesDigest(notesDir, p) && !ix.NormStale() && !ix.WinnowStale() && (ix.Keyed || !wantKeyed()) {
			return ix
		}
		return nil
	}
	if ix := fresh(); ix != nil {
		return ix, false, nil
	}
	// Two commands may find the index stale at once. The loser waits, then
	// finds the winner's fresh index instead of building a second one.
	var (
		ix      *Index
		rebuilt bool
	)
	err := withIndexLock(indexPath, func() (err error) {
		if ix = fresh(); ix != nil {
			return nil
		}
		ix, rebuilt, err = rebuild(indexPath, notesDir, wantKeyed(), false)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return ix, rebuilt, nil
}

// withIndexLock serializes writers of one index. It ends early on Ctrl-C or
// SIGTERM, and a crashed holder never blocks anyone (the lock is a kernel lock).
func withIndexLock(indexPath string, fn func() error) error {
	if err := os.MkdirAll(filepath.Dir(indexPath), 0o700); err != nil {
		return err
	}
	ctx, stop := fsx.SignalContext(context.Background())
	defer stop()
	return fsx.WithLock(ctx, indexPath+".lock", fn)
}

// Rebuild always writes a new index. rekey replaces the project key, which
// invalidates every tag made with the old one.
func Rebuild(indexPath, notesDir string, keyed, rekey bool) (ix *Index, rebuilt bool, err error) {
	err = withIndexLock(indexPath, func() error {
		ix, rebuilt, err = rebuild(indexPath, notesDir, keyed, rekey)
		return err
	})
	return ix, rebuilt, err
}

func rebuild(indexPath, notesDir string, keyed, rekey bool) (*Index, bool, error) {
	var key []byte
	if keyed {
		k, err := LoadKey(KeyPath(indexPath), rekey)
		if err != nil {
			return nil, false, err
		}
		key = k
	}
	ix := BuildKeyed(notesDir, ParamsFromEnv(), key)
	faultinject.Point("guard.rebuild.before-save")
	err := ix.Save(indexPath)
	faultinject.Point("guard.rebuild.after-save")
	return ix, true, err
}

// Coverage counts the text notes the index would read and lists the ones that
// yield no fingerprint at all (paths only, never text). Such a note cannot be
// caught if it is pasted into the project.
func Coverage(notesDir string, p Params) (notes int, uncovered []string) {
	p = p.normalized()
	for _, f := range listNotes(notesDir, p) {
		b, err := os.ReadFile(f.path)
		if err != nil || looksBinary(b) {
			continue
		}
		notes++
		if len(KeyedChunks(p, nil, b)) == 0 {
			uncovered = append(uncovered, f.rel)
		}
	}
	return notes, uncovered
}
