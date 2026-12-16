// Package policy reads the declarative incognito.toml and merges it in
// layers: built-in defaults, then the user file in the state home, then the
// project file in the private tree. The project file lives in .incognito/, so
// the shared repository never sees it.
//
// Merge rules: a scalar set by a later layer replaces the earlier one. A list
// is the ordered union of every layer, so a project can add guard words but
// never silently drop one the user base blocks. Environment variables stay
// the highest priority for guard thresholds and are reported by Explain, but
// they are not part of the digest.
package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
)

type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

// Issue is one lint finding; Line is 0 when it does not point at one line.
type Issue struct {
	Severity Severity `json:"severity"`
	File     string   `json:"file,omitempty"`
	Line     int      `json:"line,omitempty"`
	Key      string   `json:"key,omitempty"`
	Msg      string   `json:"msg"`
}

func (i Issue) String() string {
	where := i.File
	if i.Line > 0 {
		where = fmt.Sprintf("%s:%d", i.File, i.Line)
	}
	return fmt.Sprintf("%s: %s: %s", where, i.Severity, i.Msg)
}

// Layer is one parsed policy file.
type Layer struct {
	Name   string // "user" or "project"
	File   string
	Values map[string]Value
}

// LoadFile parses and schema-checks one file. A missing file is not an error:
// it returns a nil layer.
func LoadFile(name, path string) (*Layer, []Issue, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	vals, issues := parseTOML(data)
	for i := range issues {
		issues[i].File = path
	}
	for key, v := range vals {
		s, ok := lookup(key)
		switch {
		case !ok:
			issues = append(issues, Issue{Error, path, v.Line, key, "unknown key " + key})
			delete(vals, key)
		case s.Kind != v.Kind:
			issues = append(issues, Issue{Error, path, v.Line, key, fmt.Sprintf("%s must be of type %s", key, s.Kind)})
			delete(vals, key)
		case len(s.Enum) > 0 && !slices.Contains(s.Enum, v.Str):
			issues = append(issues, Issue{Error, path, v.Line, key, fmt.Sprintf("%s must be one of %s", key, strings.Join(s.Enum, ", "))})
		case key == "schema" && v.Int != SchemaVersion:
			issues = append(issues, Issue{Error, path, v.Line, key, fmt.Sprintf("unsupported schema %d, this build reads schema %d", v.Int, SchemaVersion)})
		}
	}
	sortIssues(issues)
	return &Layer{Name: name, File: path, Values: vals}, issues, nil
}

func sortIssues(is []Issue) {
	sort.SliceStable(is, func(a, b int) bool { return is[a].Line < is[b].Line })
}

// Origin says where a value came from.
type Origin struct {
	Layer string `json:"layer"`
	File  string `json:"file,omitempty"`
	Line  int    `json:"line,omitempty"`
}

func (o Origin) String() string {
	switch {
	case o.File == "":
		return o.Layer
	case o.Line > 0:
		return fmt.Sprintf("%s %s:%d", o.Layer, o.File, o.Line)
	}
	return o.Layer + " " + o.File
}

// Entry is one effective key with its provenance.
type Entry struct {
	Key     string   `json:"key"`
	Value   Value    `json:"-"`
	Display string   `json:"value"`
	Origins []Origin `json:"origins"`
	// Env is set when an environment variable overrides the key at run time.
	Env      string `json:"env,omitempty"`
	EnvValue string `json:"env_value,omitempty"`
}

// Effective is the merged policy.
type Effective struct {
	Entries map[string]*Entry
}

// Merge applies defaults, then each non-nil layer in order.
func Merge(layers ...*Layer) *Effective {
	e := &Effective{Entries: map[string]*Entry{}}
	for key, s := range specs {
		if s.Def != nil {
			e.set(key, *s.Def, Origin{Layer: "default"}, false)
		}
	}
	for _, l := range layers {
		if l == nil {
			continue
		}
		for key, v := range l.Values {
			e.set(key, v, Origin{Layer: l.Name, File: l.File, Line: v.Line}, v.Kind == KList)
		}
	}
	for key, en := range e.Entries {
		en.Display = en.Value.Render()
		if s, _ := lookup(key); s.Env != "" {
			if ev := envvar.Get(s.Env); ev != "" {
				en.Env, en.EnvValue = s.Env, ev
			}
		}
	}
	return e
}

func (e *Effective) set(key string, v Value, o Origin, union bool) {
	cur, ok := e.Entries[key]
	if !ok {
		e.Entries[key] = &Entry{Key: key, Value: v, Origins: []Origin{o}}
		return
	}
	if union {
		for _, s := range v.List {
			if !slices.Contains(cur.Value.List, s) {
				cur.Value.List = append(cur.Value.List, s)
			}
		}
		cur.Origins = append(cur.Origins, o)
		return
	}
	cur.Value, cur.Origins = v, []Origin{o}
}

// Sorted returns entries ordered by key.
func (e *Effective) Sorted() []*Entry {
	out := make([]*Entry, 0, len(e.Entries))
	for _, en := range e.Entries {
		out = append(out, en)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Key < out[b].Key })
	return out
}

func (e *Effective) Str(key string) string {
	if en := e.Entries[key]; en != nil {
		return en.Value.Str
	}
	return ""
}

func (e *Effective) Int(key string) int {
	if en := e.Entries[key]; en != nil {
		return en.Value.Int
	}
	return 0
}

func (e *Effective) Bool(key string) bool {
	if en := e.Entries[key]; en != nil {
		return en.Value.Bool
	}
	return false
}

func (e *Effective) List(key string) []string {
	if en := e.Entries[key]; en != nil {
		return slices.Clone(en.Value.List)
	}
	return nil
}

// Has reports whether any layer, not just a default, set the key.
func (e *Effective) Has(key string) bool {
	en := e.Entries[key]
	return en != nil && en.Origins[0].Layer != "default"
}

// Tools returns the adapter ids named in adapters.enable.
func (e *Effective) Tools() []string { return e.List("adapters.enable") }

// GuardBlock is guard.block plus private.globs: both name paths that must
// never reach the public remote.
func (e *Effective) GuardBlock() []string {
	out := e.List("guard.block")
	for _, g := range e.List("private.globs") {
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}

// Env returns the guard environment variables the policy sets, by name.
// Callers apply them only where the variable is not already set.
func (e *Effective) Env() map[string]string {
	out := map[string]string{}
	for key, en := range e.Entries {
		if s, _ := lookup(key); s.Env != "" && en.Origins[0].Layer != "default" {
			out[s.Env] = fmt.Sprint(en.Value.Int)
		}
	}
	return out
}

// Digest is a stable hash of the effective policy (defaults and layers, not
// environment overrides). Lists are sorted so order never changes it.
func (e *Effective) Digest() string {
	h := sha256.New()
	for _, en := range e.Sorted() {
		v := en.Value
		if v.Kind == KList {
			v.List = slices.Sorted(slices.Values(v.List))
		}
		fmt.Fprintf(h, "%s=%s\n", en.Key, v.Render())
	}
	return hex.EncodeToString(h.Sum(nil))
}
