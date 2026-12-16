package cli

import (
	"errors"
	"strings"

	"github.com/glincker/git-incognito/internal/syncer"
)

func init() { commands["pull"] = cmdPull }

func cmdPull(c *Ctx, args []string) error {
	fs := c.flags("pull")
	all := fs.Bool("all", false, "pull every linked project")
	dry := fs.Bool("dry-run", false, "fetch and report, change no notes")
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
	var results []syncer.Result
	var lines []string
	failed, conflicted := false, false
	for _, p := range ts {
		r := syncer.Result{Name: p.Name}
		if err := checkEntry(p); err != nil {
			r.Error = err.Error()
		} else {
			r = syncer.Pull(c.Home, p, *dry)
		}
		if r.Error == "" && !*dry {
			refreshGuardIndex(c, p)
		}
		results = append(results, r)
		lines = append(lines, r.Line())
		failed = failed || r.Error != ""
		conflicted = conflicted || len(r.Conflicts) > 0
	}
	c.Emit(results, strings.Join(lines, "\n"))
	if conflicted && !*dry {
		return quietExit{ExitUnsafe}
	}
	if failed {
		return errors.New("pull finished with errors")
	}
	return nil
}
