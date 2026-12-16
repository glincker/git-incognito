package cli

import (
	"bufio"
	"errors"
	"fmt"
	"strings"

	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/wizard"
)

func init() { commands["setup"] = cmdSetup }

func cmdSetup(c *Ctx, args []string) error { return runWizard(c, args) }

type wizardOut struct {
	OK       bool             `json:"ok"`
	Applied  bool             `json:"applied"`
	Plan     []wizard.Finding `json:"plan"`
	Hidden   []string         `json:"hidden"`
	Hooks    string           `json:"hooks,omitempty"`
	Scan     *wizardScan      `json:"scan,omitempty"`
	Messages []string         `json:"messages,omitempty"`
}

type wizardScan struct {
	OK       bool `json:"ok"`
	Files    int  `json:"files_scanned"`
	Findings int  `json:"findings"`
}

// runWizard detects agent files, shows a plan, then hides them, installs the
// guard hooks and runs a first secret scan. It only writes after a yes.
func runWizard(c *Ctx, args []string) error {
	fs := c.flags("setup")
	yes := fs.Bool("yes", false, "apply without asking")
	dry := fs.Bool("dry-run", false, "show the plan, change nothing")
	fs.Bool("wizard", false, "same as running setup")
	if err := fs.Parse(args); err != nil {
		return err
	}
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return errors.New("setup needs a git repository")
	}
	plan := wizard.Detect(info.Root)
	out := wizardOut{OK: true, Plan: plan, Hidden: []string{}}
	if out.Plan == nil {
		out.Plan = []wizard.Finding{}
	}
	var todo []wizard.Finding
	for _, f := range plan {
		if f.State == wizard.Untracked {
			todo = append(todo, f)
		}
	}
	if !c.JSON {
		fmt.Fprintf(c.Out, "checked %d tools, found %d paths\n", wizard.ToolCount(), len(plan))
		for _, f := range plan {
			fmt.Fprintf(c.Out, "  %-9s %-16s %s: %s\n", f.State, f.Tool, f.Path, f.Action)
		}
		fmt.Fprintln(c.Out, "then: install the pre-commit and pre-push guards, run a secret scan")
	}
	proceed := *yes && !*dry
	if !*yes && !*dry && !c.JSON {
		fmt.Fprint(c.Out, "apply this plan? [y/N] ")
		line, _ := bufio.NewReader(c.In).ReadString('\n')
		proceed = strings.EqualFold(strings.TrimSpace(line), "y") || strings.EqualFold(strings.TrimSpace(line), "yes")
	}
	if !proceed {
		msg := "dry run, nothing changed. Add --yes to apply."
		if !*dry && !*yes && !c.JSON {
			msg = "not applied"
		}
		out.Messages = append(out.Messages, msg)
		if c.JSON {
			c.Emit(out, "")
		} else {
			fmt.Fprintln(c.Out, msg)
		}
		return nil
	}
	for _, f := range todo {
		if err := project.AddExclude(info.Root, wizard.ExcludeLine(f)); err != nil {
			return fmt.Errorf("hide %s: %w", f.Path, err)
		}
		out.Hidden = append(out.Hidden, f.Path)
	}
	if err := project.InstallGuard(info.Root, guardBin()); err != nil {
		return fmt.Errorf("install hooks: %w", err)
	}
	out.Hooks = project.GuardHookState(info.Root)
	rep, err := guard.ScanAgentFiles(guard.ScanOptions{
		Root: info.Root, AgentFiles: true, St: guard.ScanSettingsFromEnv(),
	})
	if err != nil {
		return err
	}
	out.Applied = true
	out.Scan = &wizardScan{OK: len(rep.Findings) == 0, Files: rep.FilesScanned, Findings: len(rep.Findings)}
	if c.JSON {
		c.Emit(out, "")
	} else {
		fmt.Fprintf(c.Out, "hidden %d paths, hooks %s, scan: %d files, %d findings\n", len(out.Hidden), out.Hooks, rep.FilesScanned, len(rep.Findings))
		for _, f := range rep.Findings {
			fmt.Fprintf(c.Out, "  finding: %s:%d\n", f.Path, f.Line)
		}
	}
	if len(rep.Findings) > 0 {
		return quietExit{code: ExitUnsafe}
	}
	return nil
}
