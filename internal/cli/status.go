package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/syncer"
)

func init() { commands["status"] = cmdStatus }

type statusRow struct {
	Name      string   `json:"name"`
	Path      string   `json:"path"`
	Linked    bool     `json:"linked"`
	Dirty     bool     `json:"dirty"`
	Hidden    bool     `json:"hidden,omitempty"`
	Ahead     int      `json:"ahead"`
	Behind    int      `json:"behind"`
	Diverged  bool     `json:"diverged"`
	Merging   bool     `json:"merging,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
	LastSync  string   `json:"last_sync,omitempty"`
	Error     string   `json:"error,omitempty"`
}

func cmdStatus(c *Ctx, args []string) error {
	fs := c.flags("status")
	all := fs.Bool("all", false, "all projects")
	if err := fs.Parse(args); err != nil {
		return err
	}
	reg, err := loadRegistry(c)
	if err != nil {
		return err
	}
	ts, err := targets(c, reg, *all)
	if err != nil {
		return err
	}
	rows := make([]statusRow, 0, len(ts))
	lines := make([]string, 0, len(ts))
	for _, p := range ts {
		wt := filepath.Join(p.Path, ".incognito")
		r := statusRow{Name: p.Name, Path: p.Path}
		if err := checkEntry(p); err != nil {
			r.Error = err.Error()
			rows = append(rows, r)
			lines = append(lines, fmt.Sprintf("%s: error: %s", r.Name, r.Error))
			continue
		}
		if _, err := os.Stat(filepath.Join(wt, ".git")); err == nil {
			r.Linked = true
			st, _ := git.Run(wt, "status", "--porcelain")
			r.Dirty = st != ""
			r.Ahead = syncer.Ahead(wt)
			r.Behind = syncer.Behind(wt, p.Branch)
			r.Diverged = r.Ahead > 0 && r.Behind > 0
			r.Merging = syncer.Merging(wt)
			r.Conflicts = syncer.Conflicts(wt)
		}
		_, r.Hidden = loadHidden(c.Home, p.Name)
		if t, ok := syncer.LastSync(c.Home, p.Name); ok {
			r.LastSync = t.UTC().Format(time.RFC3339)
		}
		rows = append(rows, r)
		line := fmt.Sprintf("%s: linked=%v dirty=%v ahead=%d behind=%d diverged=%v last=%s", r.Name, r.Linked, r.Dirty, r.Ahead, r.Behind, r.Diverged, r.LastSync)
		if r.Hidden {
			line += " hidden=true"
		}
		if r.Merging {
			line += fmt.Sprintf(" conflicts: %d", len(r.Conflicts))
			if len(r.Conflicts) > 0 {
				line += " (" + strings.Join(r.Conflicts, ", ") + ")"
			}
			line += " merge in progress, fix the files then run: git incognito sync --resolve"
		}
		lines = append(lines, line)
	}
	c.Emit(rows, strings.Join(lines, "\n"))
	return nil
}
