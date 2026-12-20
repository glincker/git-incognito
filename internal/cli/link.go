package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/provider"
	"github.com/glincker/git-incognito/internal/registry"
	"github.com/glincker/git-incognito/internal/store"
)

func init() { commands["link"] = cmdLink }

type linkOpts struct {
	Store, Remote, Name, Scope string
	Guard                      bool
}

func cmdLink(c *Ctx, args []string) error {
	fs := c.flags("link")
	var o linkOpts
	fs.StringVar(&o.Store, "store", "central", "central or dedicated")
	fs.StringVar(&o.Remote, "remote", "", "private remote URL (dedicated only)")
	fs.StringVar(&o.Name, "name", "", "project name (default: folder name)")
	fs.StringVar(&o.Scope, "scope", "", "repo subfolder that gets its own private layer (monorepo package)")
	fs.BoolVar(&o.Guard, "guard", false, "install pre-commit and pre-push guards")
	if err := fs.Parse(args); err != nil {
		return err
	}
	p, err := linkProject(c, o)
	if err != nil {
		return err
	}
	c.Emit(map[string]any{"ok": true, "project": p}, "linked "+p.Name+" -> "+filepath.Join(p.Path, ".incognito"))
	return nil
}

// linkProject is shared by link and adopt.
func linkProject(c *Ctx, o linkOpts) (registry.Project, error) {
	info := project.Detect(c.Cwd)
	if info.Linked {
		return linkFromWorktree(c, info, o)
	}
	layer, scope, err := scopeDir(info, o.Scope)
	if err != nil {
		return registry.Project{}, err
	}
	name := o.Name
	if name == "" {
		name = info.Name
		if scope != "" {
			name += "-" + strings.ReplaceAll(scope, "/", "-")
		}
	}
	if err := project.ValidName(name); err != nil {
		return registry.Project{}, err
	}
	if info.IsGit && project.PointerTracked(layer) {
		return registry.Project{}, Unsafe("CLAUDE.local.md is tracked by this repo, untrack it first")
	}
	reg, err := registry.Load(store.RegistryPath(c.Home))
	if err != nil {
		return registry.Project{}, err
	}
	if e := reg.Find(name); e != nil && e.Path != layer {
		return registry.Project{}, Unsafe("a project named %s is already linked at %s, pass --name", name, e.Path)
	}
	var dir, notesRemote string
	switch o.Store {
	case "central":
		dir = store.CentralDir(c.Home)
		if !store.Exists(dir) {
			return registry.Project{}, errors.New("no store yet, run: git incognito init --remote <url>")
		}
		notesRemote = store.Remote(dir)
	case "dedicated":
		if o.Remote == "" {
			return registry.Project{}, errors.New("--remote is required with --store dedicated")
		}
		if err := store.CheckRemote(o.Remote); err != nil {
			return registry.Project{}, err
		}
		if err := provider.CheckPrivate(o.Remote); err != nil {
			return registry.Project{}, Unsafe("%v", err)
		}
		dir = store.DedicatedDir(c.Home, name)
		notesRemote = o.Remote
	default:
		return registry.Project{}, errors.New("--store must be central or dedicated")
	}
	if info.IsGit && project.SharesRemote(info.Root, notesRemote) {
		return registry.Project{}, Unsafe("notes remote %s is also a remote of this project", notesRemote)
	}
	if o.Store == "dedicated" {
		if store.Exists(dir) && store.Remote(dir) != o.Remote {
			return registry.Project{}, Unsafe("dedicated store for %s already uses remote %s", name, store.Remote(dir))
		}
		if err := store.Init(dir, o.Remote, ".gitincognitor", "dedicated notes store\n"); err != nil {
			return registry.Project{}, err
		}
	}
	wt := filepath.Join(layer, ".incognito")
	if _, err := os.Stat(wt); err == nil {
		if _, err := os.Stat(filepath.Join(wt, ".git")); err != nil {
			return registry.Project{}, Unsafe(".incognito exists and is not a notes worktree, use: git incognito adopt")
		}
	} else if err := store.AddWorktree(dir, store.Branch(name), wt, true); err != nil {
		return registry.Project{}, err
	}
	if info.IsGit {
		if err := project.AddExclude(info.Root, append(project.ExcludeLines(scope), project.LocalFileExcludes(scope)...)...); err != nil {
			return registry.Project{}, err
		}
		if o.Guard {
			if err := project.InstallGuard(info.Root, guardBin()); err != nil {
				return registry.Project{}, hooksPathError(err)
			}
		}
	}
	if err := project.WritePointer(layer); err != nil {
		return registry.Project{}, err
	}
	p := registry.Project{Name: name, Path: layer, Scope: scope, Store: o.Store, Branch: store.Branch(name), Remote: o.Remote}
	if e := reg.Find(name); e != nil {
		p.Guard = e.Guard
	}
	reg.Upsert(p)
	if err := reg.Save(store.RegistryPath(c.Home)); err != nil {
		return p, err
	}
	return p, store.CommitRegistry(store.CentralDir(c.Home), "chore: link "+name)
}

// scopeDir resolves --scope to a folder that really sits inside the repo.
func scopeDir(info project.Info, scope string) (dir, rel string, err error) {
	if scope == "" {
		return info.Root, "", nil
	}
	if !info.IsGit {
		return "", "", errors.New("--scope needs a git repository")
	}
	rel = filepath.ToSlash(filepath.Clean(scope))
	if filepath.IsAbs(scope) || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", "", fmt.Errorf("--scope must be a folder inside the repo, got %q", scope)
	}
	dir = filepath.Join(info.Root, filepath.FromSlash(rel))
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", "", fmt.Errorf("--scope folder %q does not exist", scope)
	}
	if r, err := filepath.Rel(info.Root, real); err != nil || r != filepath.FromSlash(rel) {
		return "", "", Unsafe("--scope %q resolves outside its place in the repo, refusing to follow the symlink", scope)
	}
	return dir, rel, nil
}
