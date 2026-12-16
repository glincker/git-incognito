package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/glincker/git-incognito/internal/fsx"
	"github.com/glincker/git-incognito/internal/migrate"
	"github.com/glincker/git-incognito/internal/store"
)

func init() { commands["migrate"] = cmdMigrate }

// cmdMigrate checks or upgrades the files kept under the state dir.
func cmdMigrate(c *Ctx, args []string) error {
	fs := c.flags("migrate")
	check := fs.Bool("check", false, "report format versions, change nothing")
	apply := fs.Bool("apply", false, "migrate older files forward, with a backup")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *check == *apply {
		return errors.New("usage: git incognito migrate --check|--apply [--json]")
	}
	ctx, stop := fsx.SignalContext(context.Background())
	defer stop()
	results := []migrate.Result{}
	for _, t := range migrate.Discover(c.Home, store.RegistryPath(c.Home)) {
		if *apply {
			results = append(results, migrate.Apply(ctx, t.Format, t.Path))
		} else {
			results = append(results, migrate.Check(t.Format, t.Path))
		}
	}
	failed, old := 0, 0
	for _, r := range results {
		if r.Failed() {
			failed++
		}
		if r.Status == migrate.StatusOld && r.Action != "migrated" {
			old++
		}
	}
	if c.JSON {
		c.Emit(map[string]any{"ok": failed == 0, "files": results, "failed": failed, "pending": old}, "")
	} else {
		var sb strings.Builder
		for _, r := range results {
			sb.WriteString(r.Summary() + "\n")
		}
		fmt.Fprintf(c.Out, "%s%d file(s), %d need migration, %d failed\n", sb.String(), len(results), old, failed)
	}
	if failed > 0 {
		return quietExit{code: 2}
	}
	return nil
}
