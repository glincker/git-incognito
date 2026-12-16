package cli

import (
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/project"
)

// Folder names that usually hold private notes, matched on any path segment.
var scanFolders = map[string]bool{
	"notes": true, "plans": true, "prompts": true, "scratch": true,
	"scratchpad": true, "private": true, ".notes": true, ".scratch": true,
}

// File names (or path suffixes) of agent config that is often personal.
var scanFiles = []string{
	"CLAUDE.local.md", "AGENTS.local.md", ".claude/settings.local.json",
	".cursorrules", ".windsurfrules", "CLAUDE.md", "AGENTS.md",
	".github/copilot-instructions.md",
}

type scanRow struct {
	Path       string `json:"path"`
	State      string `json:"state"`
	Kind       string `json:"kind"`
	Suggestion string `json:"suggestion"`
}

// scanMatch returns the candidate path for one repo path: a folder prefix or
// the file itself, with its kind. ok is false for ordinary files.
func scanMatch(p string) (cand, kind string, ok bool) {
	segs := strings.Split(strings.TrimSuffix(p, "/"), "/")
	for i, s := range segs {
		last := i == len(segs)-1 && !strings.HasSuffix(p, "/")
		if scanFolders[strings.ToLower(s)] && !last {
			return strings.Join(segs[:i+1], "/"), "folder", true
		}
		if s == ".cursor" && i+1 < len(segs) && segs[i+1] == "rules" {
			return strings.Join(segs[:i+2], "/"), "file", true
		}
	}
	for _, f := range scanFiles {
		if p == f || strings.HasSuffix(p, "/"+f) {
			return p, "file", true
		}
	}
	return "", "", false
}

func scanList(root string, args ...string) []string {
	out, err := git.Run(root, append([]string{"ls-files", "-z"}, args...)...)
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(strings.Trim(out, "\x00"), "\x00")
}

func suggest(state, kind, p string) string {
	switch {
	case state == "ignored":
		return "already ignored by git, nothing to do"
	case state == "tracked":
		return "tracked and shared, review it, then git rm --cached " + p + " if it is private (never moved automatically)"
	case kind == "folder":
		return "private notes, move into the private layer: git incognito adopt " + p
	}
	return "tools read it in place, keep it and add it to the local git exclude"
}

func scanRepo(root string) []scanRow {
	seen := map[string]bool{}
	var rows []scanRow
	add := func(state, p string) {
		cand, kind, ok := scanMatch(p)
		if !ok || strings.HasPrefix(cand, ".incognito") || seen[cand] {
			return
		}
		seen[cand] = true
		rows = append(rows, scanRow{cand, state, kind, suggest(state, kind, cand)})
	}
	for _, p := range scanList(root, "--cached") {
		add("tracked", p)
	}
	for _, p := range scanList(root, "-o", "--exclude-standard") {
		add("untracked", p)
	}
	for _, p := range scanList(root, "-o", "-i", "--exclude-standard", "--directory") {
		add("ignored", p)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	return rows
}

type scanResult struct {
	Row     scanRow `json:"row"`
	Applied string  `json:"applied,omitempty"`
	Error   string  `json:"error,omitempty"`
}

// runScan lists candidates. With apply it adopts untracked folders through
// adopt (verified push before any removal) and excludes untracked files.
func runScan(c *Ctx, apply bool) error {
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return errors.New("--scan needs a git repository")
	}
	rows := scanRepo(info.Root)
	var lines []string
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf("%-9s %-6s %s\n          %s", r.State, r.Kind, r.Path, r.Suggestion))
	}
	if len(rows) == 0 {
		lines = append(lines, "no private-looking files found")
	}
	if !apply {
		if len(rows) > 0 {
			lines = append(lines, "dry run, nothing changed. Add --apply to adopt the untracked ones.")
		}
		c.Emit(map[string]any{"ok": true, "dry_run": true, "candidates": nonNil(rows)}, strings.Join(lines, "\n"))
		return nil
	}
	if !c.JSON {
		fmt.Fprintln(c.Out, strings.Join(lines, "\n"))
		fmt.Fprintln(c.Out, "applying:")
	}
	var results []scanResult
	failed := false
	quiet := *c
	quiet.JSON, quiet.Out = false, io.Discard
	for _, r := range rows {
		if r.State != "untracked" {
			continue
		}
		res := scanResult{Row: r}
		switch r.Kind {
		case "folder":
			if err := cmdAdopt(&quiet, []string{r.Path}); err != nil {
				res.Error = err.Error()
				failed = true
			} else {
				res.Applied = "adopted into the private layer"
			}
		default:
			if err := project.AddExclude(info.Root, "/"+path.Clean(r.Path)); err != nil {
				res.Error = err.Error()
				failed = true
			} else {
				res.Applied = "added to the local git exclude"
			}
		}
		results = append(results, res)
		if !c.JSON {
			msg := res.Applied
			if res.Error != "" {
				msg = "error: " + res.Error
			}
			fmt.Fprintf(c.Out, "  %s: %s\n", r.Path, msg)
		}
	}
	if c.JSON {
		c.Emit(map[string]any{"ok": !failed, "dry_run": false, "candidates": nonNil(rows), "results": nonNil(results)}, "")
	}
	if failed {
		return errors.New("some candidates were not applied, see above")
	}
	return nil
}
