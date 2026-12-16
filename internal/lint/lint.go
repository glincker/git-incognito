// Package lint reviews agent instruction and settings files for risky or
// conflicting content. It complements the guard scan, which finds secrets.
package lint

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/glincker/git-incognito/internal/envvar"
)

// Schema is the version of the JSON report.
const Schema = 1

// Severities, ordered: warn is below error.
const (
	SevWarn  = "warn"
	SevError = "error"
)

// Environment variables that tune the limits.
const (
	EnvMaxTokens   = "GITINCOGNITO_LINT_MAX_TOKENS"
	EnvDupMinChars = "GITINCOGNITO_LINT_DUP_MIN_CHARS"
	EnvMaxFile     = "GITINCOGNITO_LINT_MAX_FILE_BYTES"
)

// Settings holds the tunable limits.
type Settings struct {
	MaxTokens   int
	DupMinChars int
	MaxFile     int64
}

// SettingsFromEnv reads the limits, falling back to defaults.
func SettingsFromEnv() Settings {
	return Settings{
		MaxTokens:   envInt(EnvMaxTokens, 4000),
		DupMinChars: envInt(EnvDupMinChars, 40),
		MaxFile:     int64(envInt(EnvMaxFile, 1<<20)),
	}
}

func envInt(name string, def int) int {
	v := envvar.Get(name)
	n := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			return def
		}
		n = n*10 + int(r-'0')
		if n > 1<<30 {
			return def
		}
	}
	if v == "" || n == 0 {
		return def
	}
	return n
}

// Loc points at a place in a file.
type Loc struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

// Finding is one problem in one file.
type Finding struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Message  string `json:"message"`
	Excerpt  string `json:"excerpt,omitempty"`
	Fix      string `json:"fix"`
	Related  []Loc  `json:"related,omitempty"`
}

// Report is the result of one run.
type Report struct {
	Schema       int       `json:"schema"`
	OK           bool      `json:"ok"`
	Findings     []Finding `json:"findings"`
	FilesScanned int       `json:"files_scanned"`
}

// AtOrAbove counts findings whose severity reaches the gate.
func (r Report) AtOrAbove(gate string) int {
	n := 0
	for _, f := range r.Findings {
		if rank(f.Severity) >= rank(gate) {
			n++
		}
	}
	return n
}

func rank(s string) int {
	if s == SevError {
		return 2
	}
	return 1
}

// Options selects what to lint.
type Options struct {
	Root     string
	Paths    []string // explicit files or folders instead of the default list
	Settings Settings
}

// File is one loaded input.
type File struct {
	Path  string // display path, slash separated
	Abs   string
	Text  string
	Lines []string
	Size  int64
	JSON  map[string]any
}

func (f *File) isJSON() bool { return strings.HasSuffix(strings.ToLower(f.Abs), ".json") }

func (f *File) isConfig() bool {
	switch strings.ToLower(filepath.Ext(f.Abs)) {
	case ".json", ".toml", ".yaml", ".yml":
		return true
	}
	return false
}

// locate finds the first occurrence of needle, as a 1-based line and column.
func (f *File) locate(needle string) (int, int) {
	i := strings.Index(f.Text, needle)
	if i < 0 {
		return 1, 1
	}
	head := f.Text[:i]
	line := strings.Count(head, "\n") + 1
	col := utf8.RuneCountInString(head[strings.LastIndexByte(head, '\n')+1:]) + 1
	return line, col
}

// Run loads the files and applies every rule. It never writes.
func Run(o Options) (Report, error) {
	rep := Report{Schema: Schema, Findings: []Finding{}}
	paths, err := collect(o)
	if err != nil {
		return rep, err
	}
	var files []*File
	for _, p := range paths {
		f, err := load(o.Root, p, o.Settings.MaxFile)
		if err != nil {
			continue
		}
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	rep.FilesScanned = len(files)
	for _, r := range rules {
		var hits []Hit
		if r.File != nil {
			for _, f := range files {
				for _, h := range r.File(f, o.Settings) {
					h.File = f
					hits = append(hits, h)
				}
			}
		}
		if r.Set != nil {
			hits = append(hits, r.Set(files, o.Settings)...)
		}
		for _, h := range hits {
			rep.Findings = append(rep.Findings, r.finding(h))
		}
	}
	sort.SliceStable(rep.Findings, func(i, j int) bool {
		a, b := rep.Findings[i], rep.Findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.ID < b.ID
	})
	rep.OK = len(rep.Findings) == 0
	return rep, nil
}

func (r Rule) finding(h Hit) Finding {
	if h.Line == 0 {
		if h.Needle != "" {
			h.Line, h.Col = h.File.locate(h.Needle)
		} else {
			h.Line, h.Col = 1, 1
		}
	}
	if h.Col == 0 {
		h.Col = 1
	}
	ex := h.Excerpt
	if ex == "" && h.Line-1 < len(h.File.Lines) {
		ex = h.File.Lines[h.Line-1]
	}
	return Finding{
		ID: r.ID, Severity: r.Severity, Path: h.File.Path, Line: h.Line, Column: h.Col,
		Message: h.Msg, Excerpt: shorten(redact(strings.TrimSpace(ex))), Fix: r.Fix, Related: h.Related,
	}
}

func shorten(s string) string {
	const max = 140
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "..."
}

var errTooMany = errors.New("too many agent files")

const maxFiles = 500

var textExt = map[string]bool{"": true, ".md": true, ".mdc": true, ".txt": true, ".json": true, ".toml": true, ".yaml": true, ".yml": true}

type place struct {
	dir   string
	match func(rel string) bool // rel is the slash path below dir
}

func under(prefix string) func(string) bool {
	return func(rel string) bool { return strings.HasPrefix(rel, prefix) }
}

var places = []place{
	{".claude", func(rel string) bool {
		if strings.HasPrefix(rel, "rules/") || rel == "CLAUDE.md" {
			return true
		}
		return !strings.Contains(rel, "/") && strings.HasPrefix(rel, "settings") && strings.HasSuffix(rel, ".json")
	}},
	{".cursor", func(rel string) bool { return strings.HasPrefix(rel, "rules/") || rel == "mcp.json" }},
	{".codex", func(string) bool { return true }},
	{".windsurf", under("rules/")},
	{filepath.Join(".incognito", "rules"), func(string) bool { return true }},
	{filepath.Join(".incognito", "prompts"), func(string) bool { return true }},
}

var rootFiles = []string{"CLAUDE.md", "CLAUDE.local.md", "AGENTS.md", "AGENTS.override.md", ".cursorrules",
	".windsurfrules", ".mcp.json", ".github/copilot-instructions.md"}

func collect(o Options) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	add := func(p string) error {
		if seen[p] {
			return nil
		}
		if len(out) >= maxFiles {
			return errTooMany
		}
		seen[p] = true
		out = append(out, p)
		return nil
	}
	if len(o.Paths) > 0 {
		for _, p := range o.Paths {
			fi, err := os.Lstat(p)
			if err != nil {
				return nil, err
			}
			switch {
			case fi.Mode()&fs.ModeSymlink != 0:
				continue
			case fi.IsDir():
				if err := walk(p, func(string) bool { return true }, add); err != nil {
					return nil, err
				}
			case fi.Mode().IsRegular():
				if err := add(p); err != nil {
					return nil, err
				}
			}
		}
		return out, nil
	}
	for _, rf := range rootFiles {
		p := filepath.Join(o.Root, filepath.FromSlash(rf))
		if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() {
			if err := add(p); err != nil {
				return nil, err
			}
		}
	}
	for _, pl := range places {
		if err := walk(filepath.Join(o.Root, pl.dir), pl.match, add); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// walk visits regular text files under dir and never follows symlinks.
func walk(dir string, match func(rel string) bool, add func(string) error) error {
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() {
		return nil
	}
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if n := d.Name(); n == ".git" || n == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !textExt[strings.ToLower(filepath.Ext(p))] {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if !match(filepath.ToSlash(rel)) {
			return nil
		}
		return add(p)
	})
}

func load(root, abs string, capBytes int64) (*File, error) {
	fh, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	st, err := fh.Stat()
	if err != nil {
		return nil, err
	}
	buf := make([]byte, min(st.Size(), capBytes))
	n, _ := fh.Read(buf)
	buf = buf[:n]
	if !utf8.Valid(buf) {
		return nil, errors.New("not text")
	}
	f := &File{Abs: abs, Path: display(root, abs), Text: string(buf), Size: st.Size()}
	f.Lines = strings.Split(strings.ReplaceAll(f.Text, "\r\n", "\n"), "\n")
	if f.isJSON() {
		var m map[string]any
		if json.Unmarshal(buf, &m) == nil {
			f.JSON = m
		}
	}
	return f, nil
}

func display(root, abs string) string {
	if rel, err := filepath.Rel(root, abs); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(abs)
}
