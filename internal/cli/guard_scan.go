package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/project"
)

// guardScan looks for secrets in agent config files. It never writes.
func guardScan(c *Ctx, args []string) error {
	fs := c.flags("guard scan")
	agent := fs.Bool("agent-files", false, "scan agent config files on disk (the default)")
	hist := fs.Bool("history", false, "scan every historical revision of those files")
	staged := fs.Bool("staged", false, "scan the staged versions only")
	paths := fs.String("paths", "", "comma separated paths to scan instead of the default list")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *staged && *hist {
		return errors.New("use either --staged or --history, not both")
	}
	var extra []string
	for _, p := range strings.Split(*paths, ",") {
		if p = strings.TrimSpace(p); p != "" {
			extra = append(extra, p)
		}
	}
	extra = append(extra, fs.Args()...)
	rep, err := guard.ScanAgentFiles(guard.ScanOptions{
		Root: project.Detect(c.Cwd).Root, AgentFiles: *agent, History: *hist, Staged: *staged,
		Paths: extra, St: guard.ScanSettingsFromEnv(),
	})
	if err != nil {
		return err
	}
	return emitScan(c, rep)
}

func emitScan(c *Ctx, rep guard.AgentReport) error {
	if c.JSON {
		c.Emit(rep, "")
	} else if len(rep.Findings) == 0 {
		fmt.Fprintf(c.Out, "guard scan: clean (%s, %d files)\n", rep.Mode, rep.FilesScanned)
	} else {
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
			fmt.Fprintf(c.Err, "guard scan: %s [%s] %s%s\n  fix: %s\n", f.Severity, f.Kind, where, prev, f.Fix)
		}
		if rep.Truncated {
			fmt.Fprintln(c.Err, "guard scan: stopped at a size limit, raise GITINCOGNITO_SCAN_* to scan more")
		}
	}
	if !rep.OK {
		return quietExit{ExitUnsafe}
	}
	return nil
}

// doctorAgentScan counts findings for the opt-in doctor step.
func doctorAgentScan(root string) (int, bool) {
	if envvar.Get(guard.EnvScanDoctor) != "1" {
		return 0, false
	}
	rep, err := guard.ScanAgentFiles(guard.ScanOptions{Root: root, AgentFiles: true, St: guard.ScanSettingsFromEnv()})
	if err != nil {
		return 0, false
	}
	return len(rep.Findings), true
}
