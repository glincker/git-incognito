package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/guard"
)

func init() { commands["scan"] = cmdScan }

// cmdScan is the no-setup first look: agent files and history, read only.
func cmdScan(c *Ctx, args []string) error {
	fs := c.flags("scan")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("usage: git incognito scan [path]")
	}
	dir := c.Cwd
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(c.Cwd, dir)
		}
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return fmt.Errorf("scan: %s is not a directory", dir)
	}
	root := dir
	if top, err := git.Run(dir, "rev-parse", "--show-toplevel"); err == nil && top != "" {
		root = filepath.FromSlash(top)
	}
	rep, err := guard.FirstContact(root, guard.ScanSettingsFromEnv())
	if err != nil {
		return err
	}
	if c.JSON {
		c.Emit(rep, "")
	} else {
		printContact(c, rep)
	}
	if !rep.OK {
		return quietExit{ExitUnsafe}
	}
	return nil
}

func printContact(c *Ctx, rep guard.ContactReport) {
	if len(rep.Findings) == 0 {
		fmt.Fprintf(c.Out, "scan: clean (%s, %d files)\n", rep.Mode, rep.FilesScanned)
	}
	for _, f := range rep.Findings {
		where := f.Path
		if f.Line > 0 {
			where = fmt.Sprintf("%s:%d", f.Path, f.Line)
		}
		if f.Commit != "" {
			where = f.Commit + " " + where
		}
		prev := ""
		if f.Preview != "" {
			prev = " " + f.Preview
		}
		fmt.Fprintf(c.Err, "scan: %s [%s] %s%s (%s, tracked: %t, pushed: %t)\n", f.Severity, f.Kind, where, prev, f.Source, f.Tracked, f.Pushed)
	}
	if rep.Truncated {
		fmt.Fprintln(c.Err, "scan: stopped at a size limit, raise GITINCOGNITO_SCAN_* to scan more")
	}
	fmt.Fprintln(c.Out, "next steps:")
	for _, s := range rep.NextSteps {
		fmt.Fprintf(c.Out, "  %s\n", s)
	}
}
