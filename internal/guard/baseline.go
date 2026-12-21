package guard

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/glincker/git-incognito/internal/fsx"
)

// BaselineSchema is the version of the baseline file.
const BaselineSchema = 1

// BaselineEntry names one accepted finding. It holds no note or file text.
type BaselineEntry struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Path string `json:"path,omitempty"`
}

// Baseline is the set of findings a project has accepted.
type Baseline struct {
	Schema  int             `json:"schema"`
	Entries []BaselineEntry `json:"entries"`
}

// BaselinePath sits next to the index, in the state dir and never in the repo.
func BaselinePath(home, name string) string {
	return filepath.Join(home, "guard", name+".baseline.json")
}

// LoadBaseline reads a baseline. A missing file is an empty baseline.
func LoadBaseline(path string) (Baseline, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Baseline{Schema: BaselineSchema, Entries: []BaselineEntry{}}, nil
	}
	if err != nil {
		return Baseline{}, err
	}
	var bl Baseline
	if err := json.Unmarshal(b, &bl); err != nil {
		return Baseline{}, errors.New("baseline file is not valid JSON: " + err.Error())
	}
	if bl.Schema > BaselineSchema {
		return Baseline{}, errors.New("baseline file is from a newer release, upgrade git-incognito")
	}
	bl.Schema = BaselineSchema
	return bl, nil
}

// Save writes the baseline atomically with entries in a stable order.
func (b Baseline) Save(path string) error {
	sort.Slice(b.Entries, func(i, j int) bool { return b.Entries[i].ID < b.Entries[j].ID })
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return fsx.WriteFileAtomic(path, append(data, '\n'), 0o600)
}

// Add records findings and returns how many were new.
func (b *Baseline) Add(fs []Finding) int {
	have := map[string]bool{}
	for _, e := range b.Entries {
		have[e.ID] = true
	}
	n := 0
	for _, f := range Stamp(fs) {
		if f.ID == "" || have[f.ID] {
			continue
		}
		have[f.ID] = true
		b.Entries = append(b.Entries, BaselineEntry{ID: f.ID, Kind: f.Kind, Path: f.Path})
		n++
	}
	return n
}

// Filter drops baselined findings and returns the rest and the drop count.
func (b Baseline) Filter(fs []Finding) ([]Finding, int) {
	if len(b.Entries) == 0 {
		return fs, 0
	}
	have := map[string]bool{}
	for _, e := range b.Entries {
		have[e.ID] = true
	}
	out := make([]Finding, 0, len(fs))
	dropped := 0
	for _, f := range Stamp(fs) {
		if have[f.ID] {
			dropped++
			continue
		}
		out = append(out, f)
	}
	return out, dropped
}

// Prune drops entries whose ID is not in fs and returns how many were removed.
func (b *Baseline) Prune(fs []Finding) int {
	if len(b.Entries) == 0 {
		return 0
	}
	live := map[string]bool{}
	for _, f := range Stamp(fs) {
		if f.ID != "" {
			live[f.ID] = true
		}
	}
	kept := make([]BaselineEntry, 0, len(b.Entries))
	removed := 0
	for _, e := range b.Entries {
		if live[e.ID] {
			kept = append(kept, e)
			continue
		}
		removed++
	}
	b.Entries = kept
	return removed
}

// Stamp fills a missing ID from the kind, path and detail. Fingerprint
// findings already carry an ID built from the matched tags.
func Stamp(fs []Finding) []Finding {
	for i := range fs {
		if fs[i].ID == "" {
			fs[i].ID = hashID(fs[i].Kind, fs[i].Path, fs[i].Detail)
		}
	}
	return fs
}

func hashID(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(strconv.Itoa(len(p)) + ":" + p))
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// tagID is the ID of a fingerprint finding: the kind, the path and the set
// of matched tags, so moving the lines in the file keeps the same ID.
func tagID(kind, path string, hits []uint64) string {
	tags := append([]uint64(nil), hits...)
	sort.Slice(tags, func(i, j int) bool { return tags[i] < tags[j] })
	parts := make([]string, 0, len(tags)+2)
	parts = append(parts, kind, path)
	for _, t := range tags {
		parts = append(parts, strconv.FormatUint(t, 16))
	}
	return hashID(parts...)
}
