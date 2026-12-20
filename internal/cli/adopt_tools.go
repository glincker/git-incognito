package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/syncer"
)

const adoptToolsSchema = "git-incognito/adopt-tools/v1"

// toolSource maps one tool folder onto one notes folder.
type toolSource struct {
	tool, dir, notes string
	skills           bool // one item per sub folder instead of per file
}

var toolSources = []toolSource{
	{"cursor", ".cursor/rules", "rules", false},
	{"cline", ".clinerules", "rules", false},
	{"roo", ".roo/rules", "rules", false},
	{"continue", ".continue/rules", "rules", false},
	{"claude", ".claude/rules", "rules", false},
	{"claude", ".claude/commands", "prompts", false},
	{"claude", ".claude/skills", "skills", true},
}

type toolMove struct{ from, to string } // both slash paths, from is project relative, to notes relative

type toolItem struct {
	Tool   string `json:"tool"`
	Path   string `json:"path"`
	Dest   string `json:"dest"`
	Status string `json:"status"` // move, tracked, linked, conflict, refused
	Reason string `json:"reason,omitempty"`
	moves  []toolMove
}

// planToolAdopt looks at the known tool folders in the project root only.
// It reads no file contents and never follows a symlink.
func planToolAdopt(root, notes string) ([]toolItem, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	var items []toolItem
	claimed := map[string]string{}
	for _, s := range toolSources {
		if bad := linkedSourceDir(root, s.dir); bad != "" {
			items = append(items, toolItem{Tool: s.tool, Path: bad, Dest: s.notes, Status: "refused",
				Reason: "a folder on this path is a symlink, replace it with a real folder first"})
			continue
		}
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(s.dir)))
		if err != nil {
			continue
		}
		for _, e := range entries {
			rel := path.Join(s.dir, e.Name())
			it := toolItem{Tool: s.tool, Path: rel, Dest: path.Join(s.notes, e.Name())}
			switch {
			case e.Type()&fs.ModeSymlink != 0:
				classifyLink(&it, filepath.Join(root, filepath.FromSlash(rel)), realRoot)
			case s.skills && e.IsDir():
				if err := planSkill(&it, root, rel); err != nil {
					return nil, err
				}
			case !s.skills && e.Type().IsRegular() && isTextRule(e.Name()):
				it.moves = []toolMove{{rel, it.Dest}}
			default:
				continue
			}
			if it.Status == "" {
				it.Status = "move"
				finishItem(&it, root, notes, claimed)
			}
			items = append(items, it)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Path < items[j].Path })
	return items, nil
}

// linkedSourceDir returns the first component of dir that is a symlink, so a
// linked .cursor or .claude is never followed out of the project.
func linkedSourceDir(root, dir string) string {
	cur := ""
	for _, part := range strings.Split(dir, "/") {
		cur = path.Join(cur, part)
		fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(cur)))
		if err != nil {
			return ""
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			return cur
		}
	}
	return ""
}

func isTextRule(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".md" || ext == ".mdc"
}

// classifyLink separates a link into the notes (already adapter output) from
// links that point elsewhere. Neither is ever followed or moved.
func classifyLink(it *toolItem, full, realRoot string) {
	target, err := filepath.EvalSymlinks(full)
	switch {
	case err != nil:
		it.Status, it.Reason = "refused", "broken symlink, remove it or replace it with the real file"
	case within(filepath.Join(realRoot, ".incognito"), target):
		it.Status, it.Reason = "linked", "already a link into the notes"
	case !within(realRoot, target):
		it.Status, it.Reason = "refused", "symlink points outside the project"
	default:
		it.Status, it.Reason = "refused", "symlink, replace it with the real file first"
	}
}

func planSkill(it *toolItem, root, rel string) error {
	base := filepath.Join(root, filepath.FromSlash(rel))
	return filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		sub, _ := filepath.Rel(base, p)
		sub = filepath.ToSlash(sub)
		switch {
		case sub == ".":
		case d.Name() == ".git":
			it.Status, it.Reason = "refused", "nested git entry, adopt would lose its history"
		case d.Type()&fs.ModeSymlink != 0:
			it.Status, it.Reason = "refused", "contains a symlink, replace it with the real file first"
		case d.IsDir():
		case d.Type().IsRegular():
			it.moves = append(it.moves, toolMove{path.Join(rel, sub), path.Join(it.Dest, sub)})
		default:
			it.Status, it.Reason = "refused", "contains a file that is not regular"
		}
		return nil
	})
}

// finishItem applies the skip and conflict rules once the moves are known.
func finishItem(it *toolItem, root, notes string, claimed map[string]string) {
	if len(it.moves) == 0 {
		it.Status, it.Reason = "refused", "nothing to move"
		return
	}
	out, err := git.Run(root, "--literal-pathspecs", "ls-files", "--", it.Path)
	if err != nil {
		it.Status, it.Reason = "refused", "could not check whether git tracks this path"
		return
	}
	if out != "" {
		it.Status, it.Reason = "tracked", "tracked by the project repo, shared with your team"
		return
	}
	for _, m := range it.moves {
		if other, ok := claimed[m.to]; ok {
			it.Status, it.Reason = "conflict", m.to+" is also the destination of "+other
			return
		}
		have, err := os.ReadFile(filepath.Join(notes, filepath.FromSlash(m.to)))
		if err != nil {
			continue
		}
		if want, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(m.from))); err != nil || !bytes.Equal(have, want) {
			it.Status, it.Reason = "conflict", m.to+" already exists in the notes and differs"
			return
		}
	}
	for _, m := range it.moves {
		claimed[m.to] = it.Path
	}
}

func toolIDs(items []toolItem) []string {
	seen := map[string]bool{}
	ids := []string{}
	for _, it := range items {
		if it.Status == "move" && !seen[it.Tool] {
			seen[it.Tool] = true
			ids = append(ids, it.Tool)
		}
	}
	sort.Strings(ids)
	return ids
}

func countStatus(items []toolItem, st string) int {
	n := 0
	for _, it := range items {
		if it.Status == st {
			n++
		}
	}
	return n
}

func (it toolItem) line() string {
	if it.Status == "move" {
		return fmt.Sprintf("move     %s -> .incognito/%s", it.Path, it.Dest)
	}
	return fmt.Sprintf("%-8s %s: %s", it.Status, it.Path, it.Reason)
}

func reportToolPlan(c *Ctx, items []toolItem, dry bool, moved int) error {
	unsafe := countStatus(items, "conflict")+countStatus(items, "refused") > 0
	var b strings.Builder
	for _, it := range items {
		b.WriteString(it.line() + "\n")
	}
	if len(items) == 0 {
		b.WriteString("no private tool files found to adopt\n")
	}
	ids := toolIDs(items)
	next := []string{}
	for _, id := range ids {
		next = append(next, "git incognito adapters apply --tool "+id)
	}
	switch {
	case dry && countStatus(items, "move") > 0 && !unsafe:
		b.WriteString("dry run, nothing written. Run again with --apply to move them.\n")
	case !dry && moved > 0:
		b.WriteString(fmt.Sprintf("adopted %d item(s). Regenerate the tool links:\n", moved))
	}
	if !dry || len(next) > 0 && !unsafe {
		for _, n := range next {
			b.WriteString("  " + n + "\n")
		}
	}
	c.Emit(map[string]any{"schema": adoptToolsSchema, "ok": !unsafe, "dry_run": dry, "adopted": moved, "items": nonNil(items), "next": next},
		strings.TrimRight(b.String(), "\n"))
	if unsafe {
		return quietExit{ExitUnsafe}
	}
	return nil
}

// adoptTools moves known untracked tool files into the notes layout. It uses
// the same copy, push, verify, remove steps as folder adopt.
func adoptTools(c *Ctx, apply bool) error {
	info := project.Detect(c.Cwd)
	if info.Linked {
		return Unsafe("adopt moves files into the notes store, run it in the primary worktree %s", info.Main)
	}
	items, err := planToolAdopt(info.Root, filepath.Join(info.Root, ".incognito"))
	if err != nil {
		return err
	}
	if !apply {
		return reportToolPlan(c, items, true, 0)
	}
	if countStatus(items, "conflict")+countStatus(items, "refused") > 0 {
		return reportToolPlan(c, items, false, 0)
	}
	var todo []toolItem
	for _, it := range items {
		if it.Status == "move" {
			todo = append(todo, it)
		}
	}
	if len(todo) == 0 {
		return reportToolPlan(c, items, false, 0)
	}
	p, err := linkProject(c, linkOpts{Store: "central"})
	if err != nil {
		return err
	}
	wt := filepath.Join(p.Path, ".incognito")
	for _, it := range todo {
		for _, m := range it.moves {
			to := filepath.Join(wt, filepath.FromSlash(m.to))
			if _, err := os.Lstat(to); err == nil && !sameBytes(filepath.Join(info.Root, filepath.FromSlash(m.from)), to) {
				return Unsafe("%s already exists in the notes and differs, nothing was removed", m.to)
			}
			if err := copyOne(filepath.Join(info.Root, filepath.FromSlash(m.from)), to); err != nil {
				return err
			}
		}
	}
	r := syncer.Sync(c.Home, p, 0, time.Now(), true)
	if r.Error != "" || (!r.Pushed && syncer.Ahead(wt) > 0) {
		return errors.New("kept the originals, notes not pushed yet: " + r.Error)
	}
	if err := verifyToolMoves(wt, todo); err != nil {
		return err
	}
	if err := removeToolMoves(info.Root, wt, p.Branch, todo); err != nil {
		return err
	}
	return reportToolPlan(c, items, false, len(todo))
}

func sameBytes(a, b string) bool {
	x, err1 := os.ReadFile(a)
	y, err2 := os.ReadFile(b)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}

// verifyToolMoves proves every destination is committed, so removing the
// originals cannot lose data.
func verifyToolMoves(wt string, items []toolItem) error {
	out, err := git.Run(wt, "--literal-pathspecs", "ls-files", "-z")
	if err != nil {
		return err
	}
	tracked := map[string]bool{}
	for _, f := range strings.Split(out, "\x00") {
		tracked[f] = true
	}
	var missing []string
	for _, it := range items {
		for _, m := range it.moves {
			if !tracked[m.to] {
				missing = append(missing, m.to)
			}
		}
	}
	if st, _ := git.Run(wt, "status", "--porcelain", "--ignored"); st != "" && len(missing) == 0 {
		missing = append(missing, "(uncommitted or ignored files in notes)")
	}
	if len(missing) > 0 {
		return fmt.Errorf("kept the originals, not committed to the notes branch: %s", strings.Join(missing, ", "))
	}
	return nil
}

// removeToolMoves deletes only files whose bytes equal the committed copy.
func removeToolMoves(root, wt, branch string, items []toolItem) error {
	var kept []string
	for _, it := range items {
		for _, m := range it.moves {
			from := filepath.Join(root, filepath.FromSlash(m.from))
			same, err := sameAsCommitted(from, wt, branch+":"+m.to)
			if err != nil || !same {
				kept = append(kept, m.from)
				continue
			}
			if err := os.Remove(from); err != nil {
				return err
			}
		}
		if len(it.moves) > 1 || strings.HasPrefix(it.Dest, "skills/") {
			removeEmptyTree(filepath.Join(root, filepath.FromSlash(it.Path)))
		}
	}
	if len(kept) > 0 {
		return fmt.Errorf("kept %d file(s) that differ from the notes copy (edited after copying): %s; rerun adopt --tools --apply", len(kept), strings.Join(kept, ", "))
	}
	return nil
}

// removeEmptyTree removes empty directories bottom up, never a non-empty one.
func removeEmptyTree(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i])
	}
}
