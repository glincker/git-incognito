package adapter

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/glincker/git-incognito/internal/fsx"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/project"
)

const SchemaVersion = "git-incognito/adapters/v1"

// SizeError means generated content exceeds an adapter's documented byte limit.
type SizeError struct {
	Path        string
	Size, Limit int
}

func (e *SizeError) Error() string {
	return fmt.Sprintf("%s would be %d bytes, over the %d byte limit; trim the notes under rules/", e.Path, e.Size, e.Limit)
}

type Project struct {
	Root  string
	Notes string
	IsGit bool
	// NoAgentsImport turns off the AGENTS.md import line in the claude block.
	NoAgentsImport bool
}

type Item struct {
	Adapter string `json:"adapter"`
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Action  string `json:"action"`
	Reason  string `json:"reason,omitempty"`

	link    string
	content []byte
	block   bool
	blockID string
}

const (
	Create    = "create"
	Update    = "update"
	Unchanged = "unchanged"
	Conflict  = "conflict"
)

type Entry struct {
	Adapter string `json:"adapter"`
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Link    string `json:"link,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
}

type Manifest struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

func LoadManifest(path string) (*Manifest, error) {
	m := &Manifest{Version: 1}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

func (m *Manifest) Save(path string) error {
	sort.Slice(m.Entries, func(i, j int) bool { return m.Entries[i].Path < m.Entries[j].Path })
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsx.WriteFileAtomic(path, append(b, '\n'), 0o644)
}

func (m *Manifest) find(path string) *Entry {
	for i := range m.Entries {
		if m.Entries[i].Path == path {
			return &m.Entries[i]
		}
	}
	return nil
}

func (m *Manifest) drop(path string) {
	out := m.Entries[:0]
	for _, e := range m.Entries {
		if e.Path != path {
			out = append(out, e)
		}
	}
	m.Entries = out
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func inside(root, p string) bool {
	r, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	q, err := filepath.EvalSymlinks(p)
	if err != nil {
		return false
	}
	return q == r || strings.HasPrefix(q, r+string(filepath.Separator))
}

// safeTarget refuses a target path whose existing parents are symlinks, so a
// write can never land outside the project.
func safeTarget(root, rel string) error {
	rel = filepath.Clean(rel)
	if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("target is outside the project")
	}
	cur := root
	parts := strings.Split(rel, string(filepath.Separator))
	for _, part := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("parent %s is a symlink, refusing to follow it", filepath.ToSlash(strings.TrimPrefix(cur, root+string(filepath.Separator))))
		}
		if !fi.IsDir() {
			return fmt.Errorf("parent %s is not a directory", filepath.Base(cur))
		}
	}
	return nil
}

func tracked(p Project, rel string) bool {
	if !p.IsGit {
		return false
	}
	out, err := git.Run(p.Root, "ls-files", "--", rel)
	return err == nil && out != ""
}

type source struct {
	name, file, path string
}

// entries lists usable notes entries for a target and any refused ones.
func entries(p Project, t Target) (ok []source, bad []string, err error) {
	dir := filepath.Join(p.Notes, t.Source)
	des, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if !inside(p.Root, dir) {
		return nil, []string{t.Source + "/ resolves outside the project"}, nil
	}
	for _, de := range des {
		n := de.Name()
		if strings.HasPrefix(n, ".") {
			continue
		}
		full := filepath.Join(dir, n)
		fi, err := os.Stat(full)
		if err != nil {
			bad = append(bad, t.Source+"/"+n+" is a broken link")
			continue
		}
		want := fi.Mode().IsRegular()
		name := n
		if t.Entry == "dir" {
			want = fi.IsDir()
		} else {
			ext := filepath.Ext(n)
			want = want && (ext == ".md" || ext == ".mdc")
			name = strings.TrimSuffix(n, ext)
		}
		if !want {
			continue
		}
		if !nameRe.MatchString(name) {
			bad = append(bad, t.Source+"/"+n+" has a name that is not safe for a path")
			continue
		}
		if !inside(p.Root, full) {
			bad = append(bad, t.Source+"/"+n+" is a symlink that escapes the project")
			continue
		}
		ok = append(ok, source{name: name, file: n, path: full})
	}
	return ok, bad, nil
}

func expand(tpl string, s source) string {
	return strings.NewReplacer("{name}", s.name, "{file}", s.file).Replace(tpl)
}

func readSource(s source) ([]byte, error) { return os.ReadFile(s.path) }

// Plan computes what apply would do. A size-cap breach is a hard error.
func Plan(p Project, ads []Adapter, m *Manifest) ([]Item, error) {
	var items []Item
	for _, a := range ads {
		var mine []Item
		for _, t := range a.Targets {
			its, err := planTarget(p, a, t)
			if err != nil {
				return nil, err
			}
			mine = append(mine, its...)
		}
		items = append(items, withoutLoneBlock(mine)...)
	}
	for i := range items {
		classify(p, &items[i], m)
	}
	return items, nil
}

// withoutLoneBlock drops the pointer block when the adapter links nothing.
func withoutLoneBlock(its []Item) []Item {
	for _, it := range its {
		if !it.block {
			return its
		}
	}
	return nil
}

func planTarget(p Project, a Adapter, t Target) ([]Item, error) {
	if t.Layout == "single" {
		body := t.Body
		if a.ID == "claude" && WantsAgentsImport(p) {
			body += importLine + "\n"
		}
		blk := blockText(a.ID, body)
		return []Item{{Adapter: a.ID, Path: t.Path, Kind: "block", content: []byte(blk), block: true, blockID: a.ID}}, nil
	}
	ents, bad, err := entries(p, t)
	if err != nil {
		return nil, err
	}
	var items []Item
	for _, b := range bad {
		items = append(items, Item{Adapter: a.ID, Path: filepath.ToSlash(t.Path), Kind: "refused", Action: Conflict, Reason: b})
	}
	if len(ents) == 0 {
		return items, nil
	}
	if t.Layout == "merged" {
		var buf bytes.Buffer
		buf.WriteString(t.Header)
		for _, s := range ents {
			b, err := readSource(s)
			if err != nil {
				return nil, err
			}
			fmt.Fprintf(&buf, "\n## %s\n\n%s\n", s.name, strings.TrimSpace(string(b)))
		}
		if t.MaxBytes > 0 && buf.Len() > t.MaxBytes {
			return nil, &SizeError{Path: t.Path, Size: buf.Len(), Limit: t.MaxBytes}
		}
		return append(items, Item{Adapter: a.ID, Path: t.Path, Kind: "file", content: buf.Bytes()}), nil
	}
	for _, s := range ents {
		rel := filepath.ToSlash(expand(t.Path, s))
		it := Item{Adapter: a.ID, Path: rel}
		if t.Mode == "symlink" {
			it.Kind = "link"
			l, err := filepath.Rel(filepath.Dir(filepath.Join(p.Root, rel)), s.path)
			if err != nil {
				return nil, err
			}
			it.link = l
		} else {
			it.Kind = "file"
			b, err := readSource(s)
			if err != nil {
				return nil, err
			}
			if t.Frontmatter != "" && !bytes.HasPrefix(b, []byte("---")) {
				b = append([]byte(expand(t.Frontmatter, s)), b...)
			}
			it.content = b
		}
		items = append(items, it)
	}
	return items, nil
}

func blockMarks(id string) (string, string) {
	return "<!-- git-incognito:adapter:" + id + ":start -->", "<!-- git-incognito:adapter:" + id + ":end -->"
}

func blockText(id, body string) string {
	s, e := blockMarks(id)
	return s + "\n" + body + e + "\n"
}

func classify(p Project, it *Item, m *Manifest) {
	if it.Action == Conflict {
		return
	}
	conflict := func(format string, a ...any) { it.Action = Conflict; it.Reason = fmt.Sprintf(format, a...) }
	if err := safeTarget(p.Root, it.Path); err != nil {
		conflict("%v", err)
		return
	}
	if tracked(p, it.Path) {
		conflict(ReasonTracked + ", will not touch it")
		return
	}
	abs := filepath.Join(p.Root, it.Path)
	fi, err := os.Lstat(abs)
	if errors.Is(err, os.ErrNotExist) {
		it.Action = Create
		return
	}
	if err != nil {
		conflict("%v", err)
		return
	}
	if it.block {
		classifyBlock(abs, fi, it, conflict)
		return
	}
	e := m.find(it.Path)
	if e == nil || e.Kind != it.Kind {
		conflict("existing unmanaged file, will not overwrite it")
		return
	}
	switch it.Kind {
	case "link":
		cur, err := os.Readlink(abs)
		switch {
		case err != nil || fi.Mode()&os.ModeSymlink == 0:
			conflict("managed link was replaced by something else")
		case cur == it.link:
			it.Action = Unchanged
		case cur == e.Link:
			it.Action = Update
		default:
			conflict("managed link now points elsewhere")
		}
	case "file":
		b, err := os.ReadFile(abs)
		switch {
		case err != nil || !fi.Mode().IsRegular():
			conflict("managed file was replaced by something else")
		case sum(b) == sum(it.content):
			it.Action = Unchanged
		case sum(b) == e.SHA256:
			it.Action = Update
		default:
			conflict("generated file was edited by hand")
		}
	}
}

func classifyBlock(abs string, fi os.FileInfo, it *Item, conflict func(string, ...any)) {
	if !fi.Mode().IsRegular() {
		conflict("not a regular file, will not edit it")
		return
	}
	b, _ := os.ReadFile(abs)
	s, e := blockMarks(it.blockID)
	i, j := bytes.Index(b, []byte(s)), bytes.Index(b, []byte(e))
	switch {
	case i < 0 || j < i:
		it.Action = Create
	case string(b[i:j+len(e)]) == strings.TrimSuffix(string(it.content), "\n"):
		it.Action = Unchanged
	default:
		it.Action = Update
	}
}

func writeBlock(abs, id string, content []byte) error {
	b, _ := os.ReadFile(abs)
	s, e := blockMarks(id)
	i, j := bytes.Index(b, []byte(s)), bytes.Index(b, []byte(e))
	var out []byte
	if i >= 0 && j > i {
		rest := bytes.TrimPrefix(b[j+len(e):], []byte("\n"))
		out = append(append(append([]byte{}, b[:i]...), content...), rest...)
	} else {
		out = append([]byte{}, b...)
		if len(out) > 0 && out[len(out)-1] != '\n' {
			out = append(out, '\n')
		}
		out = append(out, content...)
	}
	return os.WriteFile(abs, out, 0o644)
}

func stripBlock(abs, id string) error {
	b, err := os.ReadFile(abs)
	if err != nil {
		return nil
	}
	s, e := blockMarks(id)
	i, j := bytes.Index(b, []byte(s)), bytes.Index(b, []byte(e))
	if i < 0 || j < i {
		return nil
	}
	rest := append(append([]byte{}, b[:i]...), bytes.TrimPrefix(b[j+len(e):], []byte("\n"))...)
	if len(bytes.TrimSpace(rest)) == 0 {
		return os.Remove(abs)
	}
	return os.WriteFile(abs, rest, 0o644)
}

// Conflicts returns the items that block an apply.
func Conflicts(items []Item) []Item {
	var out []Item
	for _, it := range items {
		if it.Action == Conflict {
			out = append(out, it)
		}
	}
	return out
}

// LinkError reports a symlink that could not be created, which on Windows
// usually means developer mode or the symlink privilege is missing.
type LinkError struct {
	Path string
	Err  error
}

func (e *LinkError) Error() string {
	return fmt.Sprintf("cannot create link %s: %v (on Windows, enable developer mode or run with the symlink privilege)", e.Path, e.Err)
}

func (e *LinkError) Unwrap() error { return e.Err }

// excludeLines builds the git exclude patterns, always with forward slashes.
func excludeLines(items []Item) []string {
	var lines []string
	for _, it := range items {
		if it.Action == Conflict || it.block {
			continue
		}
		lines = append(lines, "/"+filepath.ToSlash(it.Path))
	}
	return lines
}

// Apply performs the plan. Callers must stop on Conflicts first.
func Apply(p Project, items []Item, m *Manifest) error {
	lines := excludeLines(items)
	if p.IsGit && len(lines) > 0 {
		if err := project.AddExclude(p.Root, lines...); err != nil {
			return err
		}
	}
	for _, it := range items {
		if it.Action != Create && it.Action != Update {
			continue
		}
		abs := filepath.Join(p.Root, it.Path)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return err
		}
		if err := safeTarget(p.Root, it.Path); err != nil {
			return err
		}
		switch it.Kind {
		case "link":
			if it.Action == Update {
				if err := os.Remove(abs); err != nil {
					return err
				}
			}
			if err := os.Symlink(it.link, abs); err != nil {
				return &LinkError{Path: it.Path, Err: err}
			}
			m.drop(it.Path)
			m.Entries = append(m.Entries, Entry{Adapter: it.Adapter, Path: it.Path, Kind: "link", Link: it.link})
		case "file":
			f, err := os.OpenFile(abs, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|openExcl(it.Action), 0o644)
			if err != nil {
				return err
			}
			_, werr := f.Write(it.content)
			if cerr := f.Close(); werr == nil {
				werr = cerr
			}
			if werr != nil {
				return werr
			}
			m.drop(it.Path)
			m.Entries = append(m.Entries, Entry{Adapter: it.Adapter, Path: it.Path, Kind: "file", SHA256: sum(it.content)})
		case "block":
			if err := writeBlock(abs, it.blockID, it.content); err != nil {
				return err
			}
			m.drop(it.Path)
			m.Entries = append(m.Entries, Entry{Adapter: it.Adapter, Path: it.Path, Kind: "block"})
		}
	}
	return nil
}

func openExcl(action string) int {
	if action == Create {
		return os.O_EXCL
	}
	return 0
}

type Removal struct {
	Adapter string `json:"adapter"`
	Path    string `json:"path"`
	Action  string `json:"action"`
	Reason  string `json:"reason,omitempty"`
}

// Remove deletes only what the manifest says this tool created and that is
// still unmodified. tools empty means every adapter.
func Remove(p Project, m *Manifest, tools []string) ([]Removal, error) {
	want := map[string]bool{}
	for _, t := range tools {
		want[t] = true
	}
	return removeWhere(p, m, func(e Entry) bool { return len(want) == 0 || want[e.Adapter] })
}

// PruneStale removes managed targets of the given adapters that the current
// plan no longer produces, for example after a note was deleted.
func PruneStale(p Project, m *Manifest, items []Item, tools []string) ([]Removal, error) {
	live := map[string]bool{}
	for _, it := range items {
		live[it.Path] = true
	}
	want := map[string]bool{}
	for _, t := range tools {
		want[t] = true
	}
	return removeWhere(p, m, func(e Entry) bool { return want[e.Adapter] && !live[e.Path] })
}

func removeWhere(p Project, m *Manifest, pick func(Entry) bool) ([]Removal, error) {
	var res []Removal
	var gone []string
	for _, e := range append([]Entry{}, m.Entries...) {
		if !pick(e) {
			continue
		}
		r := Removal{Adapter: e.Adapter, Path: e.Path, Action: "removed"}
		abs := filepath.Join(p.Root, e.Path)
		if err := safeTarget(p.Root, e.Path); err != nil {
			r.Action, r.Reason = "kept", err.Error()
			res = append(res, r)
			continue
		}
		fi, err := os.Lstat(abs)
		switch {
		case err != nil:
			r.Action, r.Reason = "missing", "already gone"
		case e.Kind == "link":
			if cur, rerr := os.Readlink(abs); rerr != nil || cur != e.Link {
				r.Action, r.Reason = "kept", "no longer the link this tool created"
			} else {
				err = os.Remove(abs)
			}
		case e.Kind == "file":
			b, rerr := os.ReadFile(abs)
			if rerr != nil || !fi.Mode().IsRegular() || sum(b) != e.SHA256 {
				r.Action, r.Reason = "kept", "changed since this tool created it"
			} else {
				err = os.Remove(abs)
			}
		case e.Kind == "block":
			err = stripBlock(abs, e.Adapter)
		}
		if err != nil {
			return res, err
		}
		if r.Action != "kept" {
			m.drop(e.Path)
			if e.Kind != "block" {
				gone = append(gone, "/"+e.Path)
			}
		}
		res = append(res, r)
	}
	if p.IsGit && len(gone) > 0 {
		if err := project.RemoveExclude(p.Root, gone...); err != nil {
			return res, err
		}
	}
	return res, nil
}

type StatusRow struct {
	Adapter string `json:"adapter"`
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	State   string `json:"state"`
}

// Status reports the health of every managed target.
func Status(p Project, m *Manifest) []StatusRow {
	rows := make([]StatusRow, 0, len(m.Entries))
	for _, e := range m.Entries {
		r := StatusRow{Adapter: e.Adapter, Path: e.Path, Kind: e.Kind, State: "ok"}
		abs := filepath.Join(p.Root, e.Path)
		fi, err := os.Lstat(abs)
		switch {
		case err != nil:
			r.State = "missing"
		case e.Kind == "link":
			if cur, rerr := os.Readlink(abs); rerr != nil || cur != e.Link {
				r.State = "modified"
			} else if _, serr := os.Stat(abs); serr != nil {
				r.State = "broken"
			}
		case e.Kind == "file":
			if b, rerr := os.ReadFile(abs); rerr != nil || !fi.Mode().IsRegular() || sum(b) != e.SHA256 {
				r.State = "modified"
			}
		case e.Kind == "block":
			if b, _ := os.ReadFile(abs); !bytes.Contains(b, []byte(strings.SplitN(blockText(e.Adapter, "x"), "\n", 2)[0])) {
				r.State = "modified"
			}
		}
		rows = append(rows, r)
	}
	return rows
}
