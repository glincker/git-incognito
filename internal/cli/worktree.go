package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/registry"
)

func init() { commands["worktree"] = cmdWorktree }

type wtResult struct {
	Worktree string `json:"worktree"`
	Layer    string `json:"layer"`
	State    string `json:"state"`
}

type wtStatus struct {
	Path    string `json:"path"`
	Branch  string `json:"branch,omitempty"`
	Primary bool   `json:"primary"`
	Linked  bool   `json:"linked"`
	Dirty   bool   `json:"dirty"`
}

const wtUsage = "usage: git incognito worktree <link|status|unlink|hook> [flags]"

func cmdWorktree(c *Ctx, args []string) error {
	if len(args) == 0 {
		return errors.New(wtUsage)
	}
	switch args[0] {
	case "link":
		return wtLink(c, args[1:])
	case "status":
		return wtStatusCmd(c, args[1:])
	case "unlink":
		return wtUnlink(c, args[1:])
	case "hook":
		return wtHook(c, args[1:])
	}
	return errors.New(wtUsage)
}

// repoProjects returns the registry rows whose layer lives in the repo rooted
// at main (the root layer and any scoped package layers).
func repoProjects(reg *registry.Registry, main string) []registry.Project {
	var out []registry.Project
	for _, p := range reg.Projects {
		if p.Path == main || strings.HasPrefix(p.Path, main+string(filepath.Separator)) {
			out = append(out, p)
		}
	}
	return out
}

// wtSource finds the primary checkout that owns the notes, honouring --from.
func wtSource(info project.Info, from string) (string, error) {
	if from == "" {
		return info.Main, nil
	}
	abs, err := filepath.Abs(from)
	if err != nil {
		return "", err
	}
	f := project.Detect(abs)
	if !f.IsGit || f.Main != info.Main {
		return "", Unsafe("--from %s is not a worktree of this repository", from)
	}
	return f.Root, nil
}

// linkOneWorktree puts every layer of the repo into worktree w.
func linkOneWorktree(w, main string, projects []registry.Project) ([]wtResult, error) {
	var res []wtResult
	for _, p := range projects {
		rel, err := filepath.Rel(main, p.Path)
		if err != nil {
			continue
		}
		d := filepath.Join(w, rel)
		r := wtResult{Worktree: w, Layer: filepath.ToSlash(rel)}
		notes := filepath.Join(p.Path, ".incognito")
		real, err := filepath.EvalSymlinks(d)
		switch {
		case err != nil:
			r.State = "skipped: folder missing in this worktree"
		case real != d:
			r.State = "conflict: folder resolves outside its place in the worktree"
		default:
			if _, err := os.Stat(filepath.Join(notes, ".git")); err != nil {
				r.State = "skipped: notes are not checked out in the primary worktree"
				break
			}
			st, err := project.LinkLayer(d, notes)
			if err != nil {
				return res, err
			}
			r.State = st
			if st != project.LayerConflict {
				lines := []string{".incognito"}
				lines = append(lines, project.ExcludeLines(filepath.ToSlash(rel))[1:]...)
				if rel == "." {
					lines = []string{".incognito", "CLAUDE.local.md"}
				}
				if err := project.AddExclude(w, lines...); err != nil {
					return res, err
				}
				if !project.PointerTracked(d) {
					if err := project.WritePointer(d); err != nil {
						return res, err
					}
				}
			}
		}
		res = append(res, r)
	}
	return res, nil
}

func conflictsIn(res []wtResult) error {
	for _, r := range res {
		if strings.HasPrefix(r.State, "conflict") {
			return Unsafe("%s/.incognito exists and is not a link to the notes: %s", r.Worktree, r.State)
		}
	}
	return nil
}

func wtLink(c *Ctx, args []string) error {
	fs := c.flags("worktree link")
	all := fs.Bool("all", false, "link every linked worktree of this repo")
	from := fs.String("from", "", "primary checkout that owns the notes")
	quiet := fs.Bool("quiet", false, "print nothing and exit 0 (for hooks)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	res, err := wtLinkRun(c, *all, *from)
	if *quiet {
		return nil
	}
	if err != nil {
		return err
	}
	lines := make([]string, 0, len(res))
	for _, r := range res {
		lines = append(lines, fmt.Sprintf("%s %s: %s", r.Worktree, r.Layer, r.State))
	}
	c.Emit(res, strings.Join(lines, "\n"))
	return conflictsIn(res)
}

func wtLinkRun(c *Ctx, all bool, from string) ([]wtResult, error) {
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return nil, errors.New("worktree link must run inside a git repository")
	}
	main, err := wtSource(info, from)
	if err != nil {
		return nil, err
	}
	reg, err := loadRegistry(c)
	if err != nil {
		return nil, err
	}
	projects := repoProjects(reg, main)
	if len(projects) == 0 {
		return nil, Unsafe("no private layer is linked in %s, run: git incognito link", main)
	}
	var dirs []string
	if all {
		wts, err := project.Worktrees(info.Root)
		if err != nil {
			return nil, err
		}
		for _, w := range wts {
			if w.Path != main && !w.Bare {
				dirs = append(dirs, w.Path)
			}
		}
	} else if info.Root != main {
		dirs = []string{info.Root}
	} else {
		return nil, Unsafe("%s is the primary worktree and already holds the notes, run this in a linked worktree or pass --all", main)
	}
	var out []wtResult
	for _, d := range dirs {
		res, err := linkOneWorktree(d, main, projects)
		out = append(out, res...)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// linkFromWorktree is what plain `link` does inside a linked worktree.
func linkFromWorktree(c *Ctx, info project.Info, o linkOpts) (registry.Project, error) {
	if o.Scope != "" {
		return registry.Project{}, Unsafe("make a scoped layer in the primary worktree %s, then run: git incognito worktree link", info.Main)
	}
	reg, err := loadRegistry(c)
	if err != nil {
		return registry.Project{}, err
	}
	projects := repoProjects(reg, info.Main)
	if len(projects) == 0 {
		return registry.Project{}, Unsafe("link the primary worktree first: cd %s && git incognito link", info.Main)
	}
	res, err := linkOneWorktree(info.Root, info.Main, projects)
	if err != nil {
		return registry.Project{}, err
	}
	return projects[0], conflictsIn(res)
}

func wtStatusCmd(c *Ctx, args []string) error {
	if err := c.flags("worktree status").Parse(args); err != nil {
		return err
	}
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return errors.New("worktree status must run inside a git repository")
	}
	reg, err := loadRegistry(c)
	if err != nil {
		return err
	}
	projects := repoProjects(reg, info.Main)
	wts, err := project.Worktrees(info.Root)
	if err != nil {
		return err
	}
	var rows []wtStatus
	var lines []string
	for _, w := range wts {
		if w.Bare {
			continue
		}
		r := wtStatus{Path: w.Path, Branch: w.Branch, Primary: w.Path == info.Main, Linked: len(projects) > 0}
		st, _ := git.Run(w.Path, "status", "--porcelain")
		r.Dirty = st != ""
		for _, p := range projects {
			notes := filepath.Join(p.Path, ".incognito")
			rel, _ := filepath.Rel(info.Main, p.Path)
			if r.Primary {
				if _, err := os.Stat(filepath.Join(notes, ".git")); err != nil {
					r.Linked = false
				}
			} else if project.LayerState(filepath.Join(w.Path, rel), notes) != project.LayerOK {
				r.Linked = false
			}
		}
		rows = append(rows, r)
		lines = append(lines, fmt.Sprintf("%s: branch=%s primary=%v linked=%v dirty=%v", r.Path, r.Branch, r.Primary, r.Linked, r.Dirty))
	}
	c.Emit(rows, strings.Join(lines, "\n"))
	return nil
}

func wtUnlink(c *Ctx, args []string) error {
	fs := c.flags("worktree unlink")
	all := fs.Bool("all", false, "unlink every linked worktree of this repo")
	if err := fs.Parse(args); err != nil {
		return err
	}
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return errors.New("worktree unlink must run inside a git repository")
	}
	reg, err := loadRegistry(c)
	if err != nil {
		return err
	}
	projects := repoProjects(reg, info.Main)
	wts, err := project.Worktrees(info.Root)
	if err != nil {
		return err
	}
	var res []wtResult
	for _, w := range wts {
		if w.Path == info.Main || w.Bare || (!*all && w.Path != info.Root) {
			continue
		}
		for _, p := range projects {
			rel, _ := filepath.Rel(info.Main, p.Path)
			state := "not linked"
			if unlinkLayerIn(filepath.Join(w.Path, rel), p) {
				state = "unlinked"
			}
			res = append(res, wtResult{Worktree: w.Path, Layer: filepath.ToSlash(rel), State: state})
		}
	}
	if len(res) == 0 {
		return Unsafe("%s is the primary worktree, use: git incognito unlink", info.Main)
	}
	lines := make([]string, 0, len(res))
	for _, r := range res {
		lines = append(lines, fmt.Sprintf("%s %s: %s", r.Worktree, r.Layer, r.State))
	}
	c.Emit(res, strings.Join(lines, "\n"))
	return nil
}

func unlinkLayerIn(d string, p registry.Project) bool {
	if !project.UnlinkLayer(d, filepath.Join(p.Path, ".incognito")) {
		return false
	}
	_ = project.RemovePointer(d)
	return true
}

// dropWorktreeLinks removes links that would dangle once p is unlinked.
func dropWorktreeLinks(info project.Info, p registry.Project) {
	wts, err := project.Worktrees(info.Root)
	if err != nil {
		return
	}
	for _, w := range wts {
		if w.Path != info.Root && !w.Bare {
			unlinkLayerIn(filepath.Join(w.Path, info.Rel), p)
		}
	}
}

func doctorWorktrees(add func(proj, name, level, detail string), p registry.Project, info project.Info) {
	wts, err := project.Worktrees(info.Root)
	if err != nil || len(wts) < 2 {
		return
	}
	notes := filepath.Join(p.Path, ".incognito")
	bad := false
	for _, w := range wts[1:] {
		d := filepath.Join(w.Path, info.Rel)
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
			continue
		}
		switch project.LayerState(d, notes) {
		case project.LayerMissing:
			add(p.Name, "worktree-layer", "warn", w.Path+" has no private layer, run: git incognito worktree link --all")
			bad = true
		case project.LayerConflict:
			add(p.Name, "worktree-layer", "warn", w.Path+"/.incognito is not a link to the notes")
			bad = true
		}
	}
	if !bad {
		add(p.Name, "worktree-layer", "ok", "")
	}
}

func wtHook(c *Ctx, args []string) error {
	if len(args) == 0 || (args[0] != "install" && args[0] != "uninstall") {
		return errors.New("usage: git incognito worktree hook <install|uninstall>")
	}
	fs := c.flags("worktree hook")
	bin := fs.String("bin", guardBin(), "binary path baked into the hook")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return errors.New("worktree hook must run inside a git repository")
	}
	if args[0] == "uninstall" {
		if err := project.RemoveCheckout(info.Root); err != nil {
			return err
		}
		c.Emit(map[string]any{"ok": true, "hook": "post-checkout", "installed": false}, "removed the post-checkout block")
		return nil
	}
	if err := project.InstallCheckout(info.Root, *bin); err != nil {
		return err
	}
	c.Emit(map[string]any{"ok": true, "hook": "post-checkout", "installed": true}, "installed the post-checkout hook, new worktrees get the private layer")
	return nil
}
