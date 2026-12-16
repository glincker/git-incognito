package cli

import (
	"errors"
	"strings"
	"time"

	"github.com/glincker/git-incognito/internal/syncer"
)

func init() { commands["sync"] = cmdSync }

func cmdSync(c *Ctx, args []string) error {
	fs := c.flags("sync")
	all := fs.Bool("all", false, "sync every linked project")
	quiet := fs.Bool("quiet", false, "always exit 0 (for hooks)")
	force := fs.Bool("force", false, "ignore the debounce window")
	pull := fs.Bool("pull", syncer.PullFromEnv(), "fetch and merge remote notes before pushing (env GITINCOGNITO_SYNC_PULL)")
	resolve := fs.Bool("resolve", false, "finish a merge after fixing conflict markers")
	if err := fs.Parse(args); err != nil {
		return err
	}
	reg, err := loadRegistry(c)
	if err != nil {
		return swallow(*quiet, err)
	}
	ts, err := targets(c, reg, *all)
	if err != nil {
		return swallow(*quiet, err)
	}
	var results []syncer.Result
	var lines []string
	failed, conflicted := false, false
	for _, p := range ts {
		r := syncer.Result{Name: p.Name}
		if err := checkEntry(p); err != nil {
			r.Error = err.Error()
		} else {
			r = syncer.SyncWith(c.Home, p, syncer.DebounceFromEnv(), time.Now(), *force, syncer.Options{Pull: *pull, Resolve: *resolve})
		}
		if r.Error == "" {
			refreshGuardIndex(c, p)
		}
		results = append(results, r)
		lines = append(lines, r.Line())
		failed = failed || r.Error != ""
		conflicted = conflicted || len(r.Conflicts) > 0
	}
	if !*quiet {
		c.Emit(results, strings.Join(lines, "\n"))
		if conflicted {
			return quietExit{ExitUnsafe}
		}
	}
	if failed && !*quiet {
		return errors.New("sync finished with errors")
	}
	return nil
}

func swallow(quiet bool, err error) error {
	if quiet {
		return nil
	}
	return err
}
