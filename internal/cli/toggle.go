package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/adapter"
	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/project"
)

func init() {
	commands["off"] = cmdOff
	commands["on"] = cmdOn
}

const pointerRel = "CLAUDE.local.md"

// fileSnap remembers one managed file so on can put back the exact bytes.
type fileSnap struct {
	Rel         string `json:"rel"`
	Existed     bool   `json:"existed"`
	Data        []byte `json:"data,omitempty"`
	Mode        uint32 `json:"mode,omitempty"`
	AfterExists bool   `json:"after_exists"`
	AfterSHA    string `json:"after_sha,omitempty"`
}

// hiddenFile is the local record of what off removed. It stays out of the
// shared registry so hiding on one machine never hides on another.
type hiddenFile struct {
	Version  int        `json:"version"`
	Done     bool       `json:"done"`
	Adapters []string   `json:"adapters"`
	Files    []fileSnap `json:"files"`
}

func hiddenPath(home, name string) string {
	return filepath.Join(home, "state", name+".hidden.json")
}

func loadHidden(home, name string) (*hiddenFile, bool) {
	b, err := os.ReadFile(hiddenPath(home, name))
	if err != nil {
		return nil, false
	}
	var h hiddenFile
	if json.Unmarshal(b, &h) != nil {
		return nil, false
	}
	return &h, true
}

func (h *hiddenFile) save(home, name string) error {
	b, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	path := hiddenPath(home, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

type toggleCtx struct {
	name  string
	root  string
	notes string
	ap    adapter.Project
	mpath string
}

func toggleSetup(c *Ctx, dir string) (toggleCtx, error) {
	var t toggleCtx
	cc := *c
	if dir != "" {
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(c.Cwd, dir)
		}
		cc.Cwd = dir
	}
	reg, err := loadRegistry(&cc)
	if err != nil {
		return t, err
	}
	ts, err := targets(&cc, reg, false)
	if err != nil {
		return t, err
	}
	p := ts[0]
	if err := checkEntry(p); err != nil {
		return t, err
	}
	info := project.Detect(cc.Cwd)
	if info.Linked {
		return t, Unsafe("this is a linked worktree, run it in %s", info.Main)
	}
	t.name, t.root, t.notes = p.Name, p.Path, filepath.Join(p.Path, ".incognito")
	if _, err := os.Stat(filepath.Join(t.notes, ".git")); err != nil {
		return t, errors.New("notes folder missing, run: git incognito restore")
	}
	if fi, err := os.Lstat(filepath.Join(t.root, pointerRel)); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return t, Unsafe("%s is a symlink, refusing to touch it", pointerRel)
	}
	t.ap = adapter.Project{Root: t.root, Notes: t.notes, IsGit: info.IsGit}
	t.mpath = filepath.Join(c.Home, "state", t.name+".adapters.json")
	return t, nil
}

func snapNow(root, rel string) (exists bool, data []byte, mode uint32, sha string) {
	abs := filepath.Join(root, rel)
	fi, err := os.Lstat(abs)
	if err != nil || !fi.Mode().IsRegular() {
		return false, nil, 0, ""
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return false, nil, 0, ""
	}
	h := sha256.Sum256(b)
	return true, b, uint32(fi.Mode().Perm()), hex.EncodeToString(h[:])
}

func excludePath(root string) string {
	out, err := git.Run(root, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join(root, out)
	}
	return out
}

func cmdOff(c *Ctx, args []string) error {
	fs := c.flags("off")
	dir := fs.String("project", "", "project folder (default: current)")
	force := fs.Bool("force", false, "hide even when the notes have unsynced changes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	t, err := toggleSetup(c, *dir)
	if err != nil {
		return err
	}
	if _, ok := loadHidden(c.Home, t.name); ok {
		c.Emit(map[string]any{"ok": true, "hidden": true, "already": true, "project": t.name}, t.name+" is already hidden")
		return nil
	}
	if st, _ := git.Run(t.notes, "status", "--porcelain"); st != "" && !*force {
		return Unsafe("notes have unsynced changes, run sync or pass --force")
	}
	m, err := adapter.LoadManifest(t.mpath)
	if err != nil {
		return err
	}
	h := &hiddenFile{Version: 1}
	rels := []string{pointerRel}
	for _, e := range m.Entries {
		if e.Kind == "block" {
			rels = append(rels, e.Path)
		}
	}
	for _, rel := range dedupe(rels) {
		ex, data, mode, _ := snapNow(t.root, rel)
		h.Files = append(h.Files, fileSnap{Rel: rel, Existed: ex, Data: data, Mode: mode})
	}
	if err := h.save(c.Home, t.name); err != nil {
		return err
	}
	var excl []byte
	xp := excludePath(t.root)
	if xp != "" {
		excl, _ = os.ReadFile(xp)
	}
	res, err := adapter.Remove(t.ap, m, nil)
	if err != nil {
		return err
	}
	if err := m.Save(t.mpath); err != nil {
		return err
	}
	if err := project.RemovePointer(t.root); err != nil {
		return err
	}
	// Exclude lines stay so a half restored tree can never show up in git status.
	if xp != "" && excl != nil {
		if err := os.WriteFile(xp, excl, 0o644); err != nil {
			return err
		}
	}
	var removed, kept []string
	seen := map[string]bool{}
	for _, r := range res {
		if r.Action == "kept" {
			kept = append(kept, r.Path)
		} else {
			removed = append(removed, r.Path)
			if !seen[r.Adapter] {
				seen[r.Adapter] = true
				h.Adapters = append(h.Adapters, r.Adapter)
			}
		}
	}
	for i := range h.Files {
		h.Files[i].AfterExists, _, _, h.Files[i].AfterSHA = snapNow(t.root, h.Files[i].Rel)
	}
	h.Done = true
	if err := h.save(c.Home, t.name); err != nil {
		return err
	}
	text := fmt.Sprintf("%s is hidden: removed %d generated path(s), notes kept at .incognito, run: git incognito on", t.name, len(removed))
	if len(kept) > 0 {
		text += "\nkept (changed by hand): " + strings.Join(kept, ", ")
	}
	c.Emit(map[string]any{"ok": true, "hidden": true, "project": t.name, "removed": nonNil(removed), "kept": nonNil(kept)}, text)
	return nil
}

func cmdOn(c *Ctx, args []string) error {
	fs := c.flags("on")
	dir := fs.String("project", "", "project folder (default: current)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	t, err := toggleSetup(c, *dir)
	if err != nil {
		return err
	}
	h, ok := loadHidden(c.Home, t.name)
	if !ok {
		c.Emit(map[string]any{"ok": true, "hidden": false, "already": true, "project": t.name}, t.name+" is already visible")
		return nil
	}
	if project.Detect(t.root).IsGit && project.PointerTracked(t.root) {
		return Unsafe("%s is tracked by this repo, untrack it first", pointerRel)
	}
	m, err := adapter.LoadManifest(t.mpath)
	if err != nil {
		return err
	}
	ads, err := adapter.LoadAll(c.Home)
	if err != nil {
		return err
	}
	var sel []adapter.Adapter
	for _, id := range h.Adapters {
		found := false
		for _, a := range ads {
			if a.ID == id {
				sel, found = append(sel, a), true
			}
		}
		if !found {
			return fmt.Errorf("adapter %q is gone, see: git incognito adapters list", id)
		}
	}
	var items []adapter.Item
	if len(sel) > 0 {
		if items, err = adapter.Plan(t.ap, sel, m); err != nil {
			return err
		}
		if bad := adapter.Conflicts(items); len(bad) > 0 {
			rep := map[string]any{"ok": false, "code": 2, "items": nonNil(items)}
			c.Emit(rep, planText(items)+"\nrefused: nothing was written, still hidden")
			return quietExit{2}
		}
	}
	untouched := map[string]bool{}
	for _, f := range h.Files {
		ex, _, _, sha := snapNow(t.root, f.Rel)
		untouched[f.Rel] = h.Done && ex == f.AfterExists && sha == f.AfterSHA
	}
	if err := project.WritePointer(t.root); err != nil {
		return err
	}
	if err := adapter.Apply(t.ap, items, m); err != nil {
		return err
	}
	if err := m.Save(t.mpath); err != nil {
		return err
	}
	for _, f := range h.Files {
		if !untouched[f.Rel] || !f.Existed {
			continue
		}
		abs := filepath.Join(t.root, f.Rel)
		if fi, err := os.Lstat(abs); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if cur, err := os.ReadFile(abs); err == nil && string(cur) != string(f.Data) {
			if err := os.WriteFile(abs, f.Data, os.FileMode(f.Mode)); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(hiddenPath(c.Home, t.name)); err != nil {
		return err
	}
	c.Emit(map[string]any{"ok": true, "hidden": false, "project": t.name, "restored": nonNil(h.Adapters)}, t.name+" is visible again")
	return nil
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
