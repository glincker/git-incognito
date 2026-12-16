package mcp

import (
	"os"
	"path/filepath"
	"time"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/registry"
	"github.com/glincker/git-incognito/internal/syncer"
)

type Status struct {
	Project  string `json:"project"`
	Mode     Mode   `json:"mode"`
	Linked   bool   `json:"linked"`
	Dirty    bool   `json:"dirty"`
	Ahead    int    `json:"ahead"`
	LastSync string `json:"last_sync,omitempty"`
}

type SyncOutcome struct {
	Committed bool   `json:"committed"`
	Pushed    bool   `json:"pushed"`
	Skipped   string `json:"skipped,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Backend carries the git facing operations so tests can replace them.
type Backend struct {
	Status func() Status
	Sync   func() SyncOutcome
}

// GitBackend wires status and sync to one registered project.
func GitBackend(home string, p registry.Project) Backend {
	wt := filepath.Join(p.Path, ".incognito")
	return Backend{
		Status: func() Status {
			s := Status{Project: p.Name}
			if _, err := os.Stat(filepath.Join(wt, ".git")); err == nil {
				s.Linked = true
				out, _ := git.Run(wt, "status", "--porcelain")
				s.Dirty = out != ""
				s.Ahead = syncer.Ahead(wt)
			}
			if t, ok := syncer.LastSync(home, p.Name); ok {
				s.LastSync = t.UTC().Format(time.RFC3339)
			}
			return s
		},
		Sync: func() SyncOutcome {
			// Debounce is skipped because the agent asked for this sync; the push is never forced.
			r := syncer.Sync(home, p, 0, time.Now(), true)
			o := SyncOutcome{Committed: r.Committed, Pushed: r.Pushed, Skipped: r.Skipped}
			if r.Error != "" {
				o.Error = "sync failed, run git incognito sync in a terminal for details"
			}
			return o
		},
	}
}
