package cli

import (
	"errors"

	"github.com/glincker/git-incognito/internal/provider"
	"github.com/glincker/git-incognito/internal/store"
)

func init() { commands["init"] = cmdInit }

func cmdInit(c *Ctx, args []string) error {
	for _, a := range args {
		if a == "--wizard" || a == "-wizard" {
			return runWizard(c, args)
		}
	}
	fs := c.flags("init")
	remote := fs.String("remote", "", "private remote URL for the store (required)")
	scan := fs.Bool("scan", false, "list private-looking files in this repo instead of creating a store")
	apply := fs.Bool("apply", false, "with --scan: adopt the untracked candidates")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *scan {
		return runScan(c, *apply)
	}
	if *apply {
		return errors.New("--apply only works with --scan")
	}
	if *remote == "" {
		return errors.New("--remote is required")
	}
	if err := store.CheckRemote(*remote); err != nil {
		return err
	}
	if err := provider.CheckPrivate(*remote); err != nil {
		return Unsafe("%v", err)
	}
	dir := store.CentralDir(c.Home)
	if err := store.Init(dir, *remote, "registry.yml", "version: 1\nprojects: []\n"); err != nil {
		return err
	}
	c.Emit(map[string]any{"ok": true, "store": dir, "remote": *remote}, "store ready at "+dir)
	return nil
}
