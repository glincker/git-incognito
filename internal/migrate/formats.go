package migrate

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/registry"
	"github.com/glincker/git-incognito/internal/space"
)

// AuditHeaderFormat is the "format" value of an optional first line in an
// audit log. Logs written today have no header and read as format 1.
const AuditHeaderFormat = "git-incognito-audit"

// Registry is registry.yml.
var Registry = Format{
	Name:    "registry",
	Current: registry.FormatVersion,
	Perm:    0o644,
	Detect: func(b []byte) (int, error) {
		var v struct {
			Version int `yaml:"version"`
		}
		if err := yaml.Unmarshal(b, &v); err != nil {
			return 0, err
		}
		return v.Version, nil
	},
	Steps: map[int]Step{0: registryV0},
}

// registryV0 writes the version key into a file that never had one.
func registryV0(b []byte) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return []byte("version: 1\nprojects: []\n"), nil
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return nil, errors.New("registry is not a mapping")
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == "version" {
			m.Content[i+1].Value, m.Content[i+1].Tag = "1", "!!int"
			return yaml.Marshal(&doc)
		}
	}
	key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "version"}
	val := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "1"}
	m.Content = append([]*yaml.Node{key, val}, m.Content...)
	return yaml.Marshal(&doc)
}

// Manifest is a space manifest (.space.toml or the sealed space.toml).
var Manifest = Format{
	Name:    "space-manifest",
	Current: space.FormatVersion,
	Perm:    0o600,
	Detect: func(b []byte) (int, error) {
		sc := bufio.NewScanner(bytes.NewReader(b))
		for sc.Scan() {
			k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
			if ok && strings.TrimSpace(k) == "version" {
				n, err := strconv.Atoi(strings.TrimSpace(v))
				if err != nil || n < 0 {
					return 0, errors.New("bad version line")
				}
				return n, nil
			}
		}
		return 0, nil
	},
	Steps: map[int]Step{0: manifestV0},
}

// manifestV0 inserts the version line before the first key.
func manifestV0(b []byte) ([]byte, error) {
	lines := strings.SplitAfter(string(b), "\n")
	at := 0
	for at < len(lines) {
		t := strings.TrimSpace(lines[at])
		if t != "" && !strings.HasPrefix(t, "#") {
			break
		}
		at++
	}
	out := append([]string{}, lines[:at]...)
	out = append(out, "version = 1\n")
	out = append(out, lines[at:]...)
	return []byte(strings.Join(out, "")), nil
}

// GuardIndex is a guard index file. The guard rebuilds a stale one on its own
// and keeps no migration steps, so this format is checked, never rewritten.
var GuardIndex = Format{
	Name:    "guard-index",
	Current: guard.IndexVersion,
	Note:    "stale index, the next guard refresh rebuilds it",
	Detect: func(b []byte) (int, error) {
		var v struct {
			Schema  int `json:"schema"`
			Version int `json:"version"`
		}
		if err := json.Unmarshal(b, &v); err != nil {
			return 0, err
		}
		if v.Schema > guard.IndexSchema {
			return v.Schema*1000 + v.Version, nil
		}
		return v.Version, nil
	},
}

// AuditLog is a hash-chained audit log. Rewriting a line would break the
// chain, so this format is checked, never rewritten.
var AuditLog = Format{
	Name:    "audit-log",
	Current: 1,
	Detect: func(b []byte) (int, error) {
		first, _, _ := bytes.Cut(b, []byte("\n"))
		if len(bytes.TrimSpace(first)) == 0 {
			return 1, nil
		}
		var h struct {
			Format  string `json:"format"`
			Version int    `json:"version"`
		}
		if err := json.Unmarshal(first, &h); err != nil {
			return 0, errors.New("first line is not JSON")
		}
		if h.Format == AuditHeaderFormat {
			return h.Version, nil
		}
		return 1, nil
	},
}

// Target is one file to look at.
type Target struct {
	Format Format
	Path   string
}

// Discover lists the persisted files under home. Missing kinds are skipped.
// Space manifests are found through the registered projects' notes folders.
func Discover(home, registryPath string) []Target {
	var out []Target
	add := func(f Format, p string) { out = append(out, Target{f, p}) }
	if _, err := os.Stat(registryPath); err == nil {
		add(Registry, registryPath)
	}
	for _, p := range globSorted(filepath.Join(home, "guard", "*.json")) {
		add(GuardIndex, p)
	}
	for _, p := range globSorted(filepath.Join(home, "state", "*.audit.jsonl")) {
		add(AuditLog, p)
	}
	if b, err := os.ReadFile(registryPath); err == nil {
		var r struct {
			Projects []struct {
				Path string `yaml:"path"`
			} `yaml:"projects"`
		}
		if yaml.Unmarshal(b, &r) == nil {
			seen := map[string]bool{}
			for _, pr := range r.Projects {
				notes := filepath.Join(registry.ExpandPath(pr.Path), ".incognito")
				if seen[notes] {
					continue
				}
				seen[notes] = true
				for _, p := range globSorted(filepath.Join(notes, "spaces", "*", space.ManifestFile)) {
					add(Manifest, p)
				}
				for _, p := range globSorted(filepath.Join(notes, "sealed", "*", "space.toml")) {
					add(Manifest, p)
				}
			}
		}
	}
	return out
}

func globSorted(pat string) []string {
	m, _ := filepath.Glob(pat)
	sort.Strings(m)
	return m
}

// Summary is a one line description for humans.
func (r Result) Summary() string {
	s := fmt.Sprintf("%-15s %-7s v%d (build reads v%d)  %s", r.Format, r.Status, r.Found, r.Current, r.Path)
	if r.Action == "migrated" {
		s += "\n  migrated, backup: " + r.Backup
	}
	if r.Action == "skipped" || (r.Note != "" && r.Status != StatusOK) {
		s += "\n  " + r.Note
	}
	if r.Error != "" {
		s += "\n  error: " + r.Error
	}
	return s
}
