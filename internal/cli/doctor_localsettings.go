package cli

import (
	"strings"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/guard"
)

func localOnlySpecs() []string {
	var s []string
	for _, f := range guard.LocalOnlyFiles {
		s = append(s, ":(glob)**/"+f)
	}
	return s
}

// doctorLocalSettings warns about per-machine agent files that are tracked or
// sit in history. It prints the untrack command and never runs it.
func doctorLocalSettings(add func(proj, name, level, detail string), name, root string) {
	spec := localOnlySpecs()
	out, _ := git.Run(root, append([]string{"-c", "core.quotepath=off", "ls-files", "--"}, spec...)...)
	warned := false
	for _, p := range strings.Split(out, "\n") {
		// A tracked root CLAUDE.local.md is already reported as pointer-tracked.
		if p = strings.TrimSpace(p); p == "" || p == "CLAUDE.local.md" {
			continue
		}
		warned = true
		add(name, "local-settings-tracked", "warn", p+" is tracked and may hold secrets. Run: git rm --cached -- "+shellQuote(p)+" ; then rotate any secret it held")
	}
	if warned {
		return
	}
	h, _ := git.Run(root, append([]string{"log", "--all", "-n", "1", "--format=%h", "--"}, spec...)...)
	if h = strings.TrimSpace(h); h != "" {
		add(name, "local-settings-tracked", "warn", "a per-machine agent file is in history (first seen near "+h+"). Rotate any secret it held, then purge it from history before sharing the repo")
		return
	}
	add(name, "local-settings-tracked", "ok", "")
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
