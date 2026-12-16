package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/lint"
	"github.com/glincker/git-incognito/internal/project"
)

func init() { commands["lint"] = cmdLint }

// cmdLint reviews agent instruction and settings files. It never writes.
func cmdLint(c *Ctx, args []string) error {
	fs := c.flags("lint")
	fs.Bool("agent-files", false, "lint the agent instruction and settings files (the default)")
	paths := fs.String("paths", "", "comma separated files or folders to lint instead of the default list")
	format := fs.String("format", "", "text, json or sarif (default text)")
	gate := fs.String("severity", lint.SevError, "lowest severity that fails the run: warn or error")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *format == "" {
		*format = "text"
		if c.JSON {
			*format = "json"
		}
	}
	if *format != "text" && *format != "json" && *format != "sarif" {
		return fmt.Errorf("unknown --format %q, use text, json or sarif", *format)
	}
	if *gate != lint.SevWarn && *gate != lint.SevError {
		return fmt.Errorf("unknown --severity %q, use warn or error", *gate)
	}
	var extra []string
	for _, p := range append(strings.Split(*paths, ","), fs.Args()...) {
		if p = strings.TrimSpace(p); p != "" {
			extra = append(extra, resolveFrom(c.Cwd, p))
		}
	}
	root := project.Detect(c.Cwd).Root
	rep, err := lint.Run(lint.Options{Root: root, Paths: extra, Settings: lint.SettingsFromEnv()})
	if err != nil {
		return err
	}
	failing := rep.AtOrAbove(*gate)
	rep.OK = failing == 0
	switch *format {
	case "json":
		c.Emit(rep, "")
	case "sarif":
		if err := lint.WriteSARIF(c.Out, rep, currentVersion().Version); err != nil {
			return err
		}
	default:
		lint.WriteText(c.Out, rep)
	}
	if failing > 0 {
		return quietExit{ExitUnsafe}
	}
	return nil
}

func resolveFrom(cwd, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(cwd, p)
}
