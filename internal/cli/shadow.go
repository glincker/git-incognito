package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/adapter"
	"github.com/glincker/git-incognito/internal/project"
)

const shadowFix = "add a line `@AGENTS.md` to CLAUDE.local.md (git incognito adapters apply --tool claude does it) or set instructionFiles to claude-md-and-agents-md in your Claude Code user settings"

// userSettings is read only, we never write it.
func userSettings() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(h, ".claude", "settings.json")
}

// shadowState returns the shadowed dirs, ignoring them when the both-files mode is set.
func shadowState(root, top string) (all []adapter.Shadow, bad []adapter.Shadow) {
	all = adapter.ScanAgents(root, top)
	if len(all) == 0 || adapter.BothFilesMode(userSettings()) {
		return all, nil
	}
	for _, s := range all {
		if s.Shadowed() {
			bad = append(bad, s)
		}
	}
	return all, bad
}

func shadowChecks(home, name, path string) []check {
	info := project.Detect(path)
	top := path
	if info.IsGit {
		top = info.Root
	}
	var out []check
	_, bad := shadowState(path, top)
	if len(bad) == 0 {
		out = append(out, check{name, "agents-shadowed", "ok", ""})
	}
	for _, s := range bad {
		rel, _ := filepath.Rel(top, s.Dir)
		out = append(out, check{name, "agents-shadowed", "warn",
			"AGENTS.md in " + rel + " is not read by Claude Code, " + strings.Join(s.Hiding, ", ") + " hides it: " + shadowFix})
	}
	m, err := adapter.LoadManifest(filepath.Join(home, "state", name+".adapters.json"))
	if err == nil && adapter.OverrideShadows(adapter.Project{Root: path, IsGit: info.IsGit}, m) {
		out = append(out, check{name, "override-shadows", "warn",
			"generated AGENTS.override.md hides the tracked AGENTS.md for Codex, run: git incognito adapters remove --tool codex"})
	} else {
		out = append(out, check{name, "override-shadows", "ok", ""})
	}
	return out
}
