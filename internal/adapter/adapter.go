package adapter

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

//go:embed builtin/*.toml
var builtinFS embed.FS

const (
	Stable       = "stable"
	Experimental = "experimental"
)

// Target maps one notes folder onto one tool location.
type Target struct {
	Source      string `json:"source"`
	Entry       string `json:"entry"`
	Mode        string `json:"mode"`
	Layout      string `json:"layout"`
	Path        string `json:"path"`
	Frontmatter string `json:"-"`
	Header      string `json:"-"`
	Body        string `json:"-"`
	MaxBytes    int    `json:"max_bytes,omitempty"`
}

type Adapter struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Status  string   `json:"status"`
	Doc     string   `json:"doc,omitempty"`
	Note    string   `json:"note,omitempty"`
	Origin  string   `json:"origin"`
	Targets []Target `json:"targets"`
}

var (
	idRe       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	topKeys    = map[string]bool{"id": true, "name": true, "status": true, "doc": true, "note": true}
	targetKeys = map[string]bool{"source": true, "entry": true, "mode": true, "layout": true, "path": true,
		"frontmatter": true, "header": true, "body": true, "max_bytes": true}
	sources = map[string]bool{"prompts": true, "skills": true, "rules": true, "agents": true, "devcontainer": true}
	// Enum tables shared by the validator and the JSON Schema.
	statuses   = []string{Stable, Experimental}
	modes      = []string{"symlink", "file", "block"}
	entryKinds = []string{"file", "dir"}
	layouts    = []string{"each", "merged", "single"}
)

func str(t *table, file, key string) (string, error) {
	v, ok := t.vals[key]
	if !ok {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s:%d: %s must be a string", file, t.lines[key], key)
	}
	return s, nil
}

func checkKeys(file string, t *table, allowed map[string]bool) error {
	bad := ""
	for k := range t.vals {
		if !allowed[k] && (bad == "" || t.lines[k] < t.lines[bad]) {
			bad = k
		}
	}
	if bad != "" {
		return fmt.Errorf("%s:%d: unknown key %q", file, t.lines[bad], bad)
	}
	return nil
}

// Parse decodes and validates one adapter definition.
func Parse(file string, data []byte, origin string) (Adapter, error) {
	doc, err := parseTOML(file, data)
	if err != nil {
		return Adapter{}, err
	}
	if err := checkKeys(file, doc.top, topKeys); err != nil {
		return Adapter{}, err
	}
	a := Adapter{Origin: origin}
	for _, f := range []struct {
		key string
		dst *string
	}{{"id", &a.ID}, {"name", &a.Name}, {"status", &a.Status}, {"doc", &a.Doc}, {"note", &a.Note}} {
		if *f.dst, err = str(doc.top, file, f.key); err != nil {
			return a, err
		}
	}
	at := func(key string) string {
		if n := doc.top.lines[key]; n > 0 {
			return fmt.Sprintf("%s:%d", file, n)
		}
		return file
	}
	if !idRe.MatchString(a.ID) {
		return a, fmt.Errorf("%s: id %q must match %s", at("id"), a.ID, idRe)
	}
	if a.Name == "" {
		return a, fmt.Errorf("%s: name is required", at("name"))
	}
	if a.Status != Stable && a.Status != Experimental {
		return a, fmt.Errorf("%s: status must be %q or %q", at("status"), Stable, Experimental)
	}
	if len(doc.targets) == 0 {
		return a, fmt.Errorf("%s: at least one [[target]] is required", file)
	}
	for _, t := range doc.targets {
		tg, err := parseTarget(file, t)
		if err != nil {
			return a, err
		}
		a.Targets = append(a.Targets, tg)
	}
	return a, nil
}

func parseTarget(file string, t *table) (Target, error) {
	var tg Target
	if err := checkKeys(file, t, targetKeys); err != nil {
		return tg, err
	}
	for _, f := range []struct {
		key string
		dst *string
	}{{"source", &tg.Source}, {"entry", &tg.Entry}, {"mode", &tg.Mode}, {"layout", &tg.Layout},
		{"path", &tg.Path}, {"frontmatter", &tg.Frontmatter}, {"header", &tg.Header}, {"body", &tg.Body}} {
		s, err := str(t, file, f.key)
		if err != nil {
			return tg, err
		}
		*f.dst = s
	}
	if v, ok := t.vals["max_bytes"]; ok {
		n, ok := v.(int)
		if !ok || n <= 0 {
			return tg, fmt.Errorf("%s:%d: max_bytes must be a positive integer", file, t.lines["max_bytes"])
		}
		tg.MaxBytes = n
	}
	if tg.Entry == "" {
		tg.Entry = "file"
	}
	if tg.Mode == "" {
		tg.Mode = "symlink"
	}
	if tg.Layout == "" {
		tg.Layout = "each"
	}
	return tg, validateTarget(file, t.start, tg)
}

func validateTarget(file string, line int, tg Target) error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%s:%d: target %q: %s", file, line, tg.Path, fmt.Sprintf(format, a...))
	}
	if tg.Path == "" || filepath.IsAbs(tg.Path) || strings.Contains(tg.Path, "..") || strings.Contains(tg.Path, `\`) {
		return bad("path must be a relative path without ..")
	}
	if !sources[tg.Source] && tg.Mode != "block" {
		return bad("source must be one of prompts, skills, rules, agents, devcontainer")
	}
	if !contains(entryKinds, tg.Entry) {
		return bad("entry must be file or dir")
	}
	hasTpl := strings.Contains(tg.Path, "{name}") || strings.Contains(tg.Path, "{file}")
	switch tg.Mode {
	case "symlink":
		if tg.Layout != "each" {
			return bad("symlink mode needs layout each")
		}
	case "file":
		if tg.Layout != "each" && tg.Layout != "merged" {
			return bad("file mode needs layout each or merged")
		}
		if tg.Entry == "dir" {
			return bad("file mode reads files, not dirs")
		}
	case "block":
		if tg.Layout != "single" || tg.Body == "" {
			return bad("block mode needs layout single and a body")
		}
	default:
		return bad("mode must be symlink, file or block")
	}
	if tg.Layout == "each" && !hasTpl {
		return bad("layout each needs {name} or {file} in path")
	}
	if tg.Layout != "each" && hasTpl {
		return bad("only layout each may use {name} or {file}")
	}
	if tg.MaxBytes > 0 && tg.Layout != "merged" {
		return bad("max_bytes only applies to layout merged")
	}
	if tg.Frontmatter != "" && !(tg.Mode == "file" && tg.Layout == "each") {
		return bad("frontmatter only applies to file mode with layout each")
	}
	return nil
}

// LoadAll returns the built-in adapters plus <home>/adapters/*.toml. A user
// adapter with a built-in id replaces it.
func LoadAll(home string) ([]Adapter, error) {
	byID := map[string]Adapter{}
	names, _ := builtinFS.ReadDir("builtin")
	for _, e := range names {
		b, err := builtinFS.ReadFile("builtin/" + e.Name())
		if err != nil {
			return nil, err
		}
		a, err := Parse("builtin/"+e.Name(), b, "builtin")
		if err != nil {
			return nil, err
		}
		byID[a.ID] = a
	}
	files, _ := filepath.Glob(filepath.Join(home, "adapters", "*.toml"))
	sort.Strings(files)
	seen := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		a, err := Parse(f, b, "user")
		if err != nil {
			return nil, err
		}
		if prev, dup := seen[a.ID]; dup {
			return nil, fmt.Errorf("%s: id %q already defined in %s", f, a.ID, prev)
		}
		seen[a.ID] = f
		byID[a.ID] = a
	}
	out := make([]Adapter, 0, len(byID))
	for _, a := range byID {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
