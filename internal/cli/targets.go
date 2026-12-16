package cli

import (
	"fmt"

	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/registry"
	"github.com/glincker/git-incognito/internal/store"
)

// checkEntry rejects registry rows whose name or branch could escape into
// other paths or be read as git options.
func checkEntry(p registry.Project) error {
	if err := project.ValidName(p.Name); err != nil {
		return err
	}
	if p.Branch != store.Branch(p.Name) {
		return fmt.Errorf("invalid branch %q for project %s", p.Branch, p.Name)
	}
	return nil
}

func loadRegistry(c *Ctx) (*registry.Registry, error) {
	return registry.Load(store.RegistryPath(c.Home))
}

// targets returns every project with all=true, else the one containing cwd.
func targets(c *Ctx, reg *registry.Registry, all bool) ([]registry.Project, error) {
	if all {
		return reg.Projects, nil
	}
	info := project.Detect(c.Cwd)
	for _, cand := range info.Candidates() {
		for _, p := range reg.Projects {
			if p.Path == cand {
				// In a linked worktree work on that worktree's own files.
				p.Path = info.Local(p.Path)
				return []registry.Project{p}, nil
			}
		}
	}
	return nil, fmt.Errorf("%s is not linked, run: git incognito link", info.Root)
}
