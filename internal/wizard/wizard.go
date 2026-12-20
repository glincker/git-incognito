// Package wizard finds agent and notes files that AI coding tools leave in a
// repo and plans how to hide them. It never reads file contents.
package wizard

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
)

// Entry is one known path pattern (relative to the repo root, glob allowed
// in the last segment) owned by a tool.
type Entry struct {
	Tool    string
	Pattern string
}

// Catalog lists the agent files of the common coding tools.
var Catalog = []Entry{
	{"Claude Code", "CLAUDE.md"},
	{"Claude Code", "CLAUDE.local.md"},
	{"Claude Code", ".claude/settings.local.json"},
	{"Claude Code", ".claude/agents"},
	{"Claude Code", ".claude/commands"},
	{"Codex", "AGENTS.md"},
	{"Codex", "AGENTS.local.md"},
	{"Codex", "AGENTS.override.md"},
	{"Codex", ".codex"},
	{"Cursor", ".cursor"},
	{"Cursor", ".cursorrules"},
	{"Cursor", ".cursorignore"},
	{"Cursor", ".cursorindexingignore"},
	{"Aider", ".aider*"},
	{"Aider", "CONVENTIONS.md"},
	{"Windsurf", ".windsurf"},
	{"Windsurf", ".windsurfrules"},
	{"Cline", ".clinerules"},
	{"Cline", ".cline"},
	{"Roo Code", ".roo"},
	{"Roo Code", ".roomodes"},
	{"Roo Code", ".roorules"},
	{"GitHub Copilot", ".github/copilot-instructions.md"},
	{"GitHub Copilot", ".github/instructions"},
	{"GitHub Copilot", ".github/prompts"},
	{"Continue", ".continue"},
	{"Continue", ".continuerc.json"},
	{"Gemini CLI", "GEMINI.md"},
	{"Gemini CLI", ".gemini"},
	{"Gemini Code Assist", ".idx"},
	{"Zed", ".rules"},
	{"Zed", ".zed"},
	{"Amp", "AGENT.md"},
	{"Amp", ".amp"},
	{"Goose", ".goosehints"},
	{"Goose", ".goose"},
	{"Junie", ".junie"},
	{"Kiro", ".kiro"},
	{"Trae", ".trae"},
	{"Augment", ".augment"},
	{"Augment", ".augment-guidelines"},
	{"opencode", ".opencode"},
	{"opencode", "opencode.json"},
	{"Qodo", ".qodo"},
	{"Tabnine", ".tabnine"},
	{"Sourcegraph Cody", ".cody"},
	{"Replit Agent", "replit.md"},
	{"Bolt", ".bolt"},
	{"Warp", "WARP.md"},
	{"Crush", ".crush"},
	{"Crush", "CRUSH.md"},
	{"Qwen Code", "QWEN.md"},
	{"Qwen Code", ".qwen"},
}

// State is how git sees a found path.
const (
	Untracked = "untracked" // will be hidden
	Tracked   = "tracked"   // shared with the team, never touched
	Hidden    = "hidden"    // already ignored or excluded
)

// Finding is one detected path.
type Finding struct {
	Tool   string `json:"tool"`
	Path   string `json:"path"`
	Dir    bool   `json:"dir"`
	State  string `json:"state"`
	Action string `json:"action"`
}

// ToolCount is the number of distinct tools in the catalog.
func ToolCount() int {
	seen := map[string]bool{}
	for _, e := range Catalog {
		seen[e.Tool] = true
	}
	return len(seen)
}

// Detect returns the catalog paths that exist under root. Symlinks are
// reported as files and never followed.
func Detect(root string) []Finding {
	var out []Finding
	seen := map[string]bool{}
	for _, e := range Catalog {
		matches := []string{filepath.Join(root, filepath.FromSlash(e.Pattern))}
		if strings.ContainsAny(e.Pattern, "*?[") {
			m, err := filepath.Glob(matches[0])
			if err != nil {
				continue
			}
			matches = m
		}
		for _, m := range matches {
			fi, err := os.Lstat(m)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(root, m)
			if err != nil {
				continue
			}
			rel = filepath.ToSlash(rel)
			if seen[rel] {
				continue
			}
			seen[rel] = true
			out = append(out, classify(root, Finding{Tool: e.Tool, Path: rel, Dir: fi.IsDir()}))
		}
	}
	out = append(out, devcontainerOffers(root)...)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// DevcontainerTool is the tool name of the dev container offer.
const DevcontainerTool = "Dev Containers"

// devcontainerOffers reports a tracked dev container setup and points at the
// adapter. It never hides these paths: the team shares them.
func devcontainerOffers(root string) []Finding {
	var out []Finding
	for _, p := range []string{".devcontainer", ".devcontainer.json"} {
		fi, err := os.Lstat(filepath.Join(root, p))
		if err != nil || !isTracked(root, p) {
			continue
		}
		out = append(out, Finding{
			Tool: DevcontainerTool, Path: p, Dir: fi.IsDir(), State: Tracked,
			Action: "keep (tracked and shared), offer: git incognito adapters apply --tool devcontainer",
		})
	}
	return out
}

func classify(root string, f Finding) Finding {
	switch {
	case isTracked(root, f.Path):
		f.State, f.Action = Tracked, "keep (tracked and shared, review it yourself)"
	case isIgnored(root, f.Path):
		f.State, f.Action = Hidden, "keep (already ignored)"
	default:
		f.State, f.Action = Untracked, "hide in the local git exclude"
	}
	return f
}

func isTracked(root, rel string) bool {
	out, err := git.Run(root, "ls-files", "-z", "--", rel)
	return err == nil && out != ""
}

func isIgnored(root, rel string) bool {
	_, err := git.Run(root, "check-ignore", "-q", "--", rel)
	return err == nil
}

// ExcludeLine is the info/exclude line for a finding, anchored at the root.
func ExcludeLine(f Finding) string {
	l := "/" + f.Path
	if f.Dir {
		l += "/"
	}
	return l
}
