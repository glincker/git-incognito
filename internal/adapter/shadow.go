package adapter

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const (
	agentsFile  = "AGENTS.md"
	importLine  = "@AGENTS.md"
	bothMode    = "claude-md-and-agents-md"
	pluginKey   = "cc-plugin-agents-md@builtin"
	settingsCap = 1 << 20
)

var claudeFiles = []string{"CLAUDE.md", filepath.Join(".claude", "CLAUDE.md"), "CLAUDE.local.md"}

// Shadow describes one directory where a Claude memory file may hide AGENTS.md.
type Shadow struct {
	Dir     string   `json:"dir"`
	Hiding  []string `json:"hiding"`
	Imports bool     `json:"imports"`
}

// Shadowed is true when the file stays unread by default in Claude Code.
func (s Shadow) Shadowed() bool { return len(s.Hiding) > 0 && !s.Imports }

// ScanAgents walks from dir up to top (inclusive) and reports each directory
// that holds AGENTS.md next to a Claude memory file.
func ScanAgents(dir, top string) []Shadow {
	var out []Shadow
	dir, top = filepath.Clean(dir), filepath.Clean(top)
	for {
		if exists(filepath.Join(dir, agentsFile)) {
			s := Shadow{Dir: dir, Hiding: []string{}}
			for _, f := range claudeFiles {
				b, err := os.ReadFile(filepath.Join(dir, f))
				if err != nil {
					continue
				}
				s.Hiding = append(s.Hiding, filepath.ToSlash(f))
				if importsAgents(b) {
					s.Imports = true
				}
			}
			out = append(out, s)
		}
		if dir == top {
			break
		}
		up := filepath.Dir(dir)
		if up == dir || !strings.HasPrefix(dir, top) {
			break
		}
		dir = up
	}
	return out
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func importsAgents(b []byte) bool {
	for _, ln := range bytes.Split(b, []byte("\n")) {
		for _, w := range strings.Fields(string(ln)) {
			if w == importLine {
				return true
			}
		}
	}
	return false
}

// BothFilesMode reads the user settings file (read only) and reports whether
// Claude Code is set to load AGENTS.md next to CLAUDE.md.
func BothFilesMode(settings string) bool {
	fi, err := os.Stat(settings)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > settingsCap {
		return false
	}
	b, err := os.ReadFile(settings)
	if err != nil {
		return false
	}
	var doc map[string]any
	if json.Unmarshal(b, &doc) != nil {
		return false
	}
	pc, _ := doc["pluginConfigs"].(map[string]any)
	return findMode(pc[pluginKey])
}

func findMode(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		if s, ok := x["instructionFiles"].(string); ok && s == bothMode {
			return true
		}
		for _, c := range x {
			if findMode(c) {
				return true
			}
		}
	}
	return false
}

// OverrideShadows reports a generated AGENTS.override.md that hides a tracked AGENTS.md.
func OverrideShadows(p Project, m *Manifest) bool {
	const ov = "AGENTS.override.md"
	return m != nil && m.find(ov) != nil && exists(filepath.Join(p.Root, ov)) && tracked(p, agentsFile)
}

// WantsAgentsImport tells the claude block to import a tracked AGENTS.md.
func WantsAgentsImport(p Project) bool { return !p.NoAgentsImport && tracked(p, agentsFile) }
