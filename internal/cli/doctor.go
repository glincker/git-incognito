package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/registry"
	"github.com/glincker/git-incognito/internal/store"
)

func init() { commands["doctor"] = cmdDoctor }

type check struct {
	Project string `json:"project,omitempty"`
	Name    string `json:"name"`
	Level   string `json:"level"`
	Detail  string `json:"detail,omitempty"`
}

func cmdDoctor(c *Ctx, args []string) error {
	fs := c.flags("doctor")
	fix := fs.Bool("fix", false, "repair what can be repaired safely (see docs/doctor.md)")
	dry := fs.Bool("dry-run", false, "show what --fix would change, write nothing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	reg, err := loadRegistry(c)
	if err != nil {
		return err
	}
	if *fix || *dry {
		return doctorFix(c, reg, *fix && !*dry)
	}
	checks := doctorChecks(c, reg)
	return doctorReport(c, checks)
}

func doctorChecks(c *Ctx, reg *registry.Registry) []check {
	var checks []check
	add := func(proj, name, level, detail string) {
		checks = append(checks, check{proj, name, level, detail})
	}
	if err := git.MinVersionOK(); err != nil {
		add("", "git-version", "fail", err.Error())
	} else {
		add("", "git-version", "ok", "")
	}
	for _, p := range reg.Projects {
		if err := checkEntry(p); err != nil {
			add(p.Name, "entry", "fail", err.Error())
			continue
		}
		wt := filepath.Join(p.Path, ".incognito")
		if _, err := os.Stat(p.Path); err != nil {
			add(p.Name, "path", "fail", "project path missing")
			continue
		}
		if project.Detect(p.Path).IsGit && project.PointerTracked(project.Detect(p.Path).Root) {
			add(p.Name, "pointer-tracked", "fail", "CLAUDE.local.md is tracked by the project repo")
		}
		if _, err := os.Stat(filepath.Join(wt, ".git")); err != nil {
			add(p.Name, "linked", "fail", ".incognito is not a notes worktree, run: git incognito restore")
			continue
		}
		add(p.Name, "linked", "ok", "")
		if _, hid := loadHidden(c.Home, p.Name); hid {
			add(p.Name, "hidden", "warn", "private layer is hidden from tools, run: git incognito on")
		}
		info := project.Detect(p.Path)
		switch guard.State(guard.IndexPath(c.Home, p.Name), wt) {
		case guard.StateFresh:
			add(p.Name, "guard-index", "ok", "")
		case guard.StateStale:
			add(p.Name, "guard-index", "warn", "notes changed since the index was built, run: git incognito guard index")
		default:
			add(p.Name, "guard-index", "warn", "no fingerprint index, run: git incognito guard index")
		}
		if _, un := guard.Coverage(wt, guard.ParamsFromEnv()); len(un) > 0 {
			add(p.Name, "guard-coverage", "warn", fmt.Sprintf("%d note(s) have no fingerprints and are not guarded (too short), e.g. %s. Lower %s, see docs/guard.md", len(un), un[0], guard.EnvSkipBelow))
		} else {
			add(p.Name, "guard-coverage", "ok", "")
		}
		if info.IsGit {
			if n, on := doctorAgentScan(info.Root); on && n > 0 {
				add(p.Name, "agent-secrets", "warn", fmt.Sprintf("%d finding(s) in agent files, run: git incognito guard scan", n))
			}
			doctorLocalSettings(add, p.Name, info.Root)
			switch project.GuardHookState(info.Root) {
			case project.HookOK:
				add(p.Name, "guard-hooks", "ok", "")
			case project.HookLegacy:
				add(p.Name, "guard-hooks", "warn", "old guard hooks, run: git incognito guard install")
			default:
				add(p.Name, "guard-hooks", "warn", "leak guard hooks not installed, run: git incognito guard install")
			}
			if project.Excluded(info.Root, project.ExcludeLines(info.Rel)[0]) {
				add(p.Name, "excluded", "ok", "")
			} else {
				add(p.Name, "excluded", "fail", project.ExcludeLines(info.Rel)[0]+" missing from the shared info/exclude")
			}
			if out, _ := git.Run(p.Path, "ls-files", ".incognito"); out != "" {
				add(p.Name, "untracked", "fail", ".incognito files are tracked by the project repo")
			} else {
				add(p.Name, "untracked", "ok", "")
			}
			doctorWorktrees(add, p, info)
			dir := store.CentralDir(c.Home)
			if p.Store == "dedicated" {
				dir = store.DedicatedDir(c.Home, p.Name)
			}
			if project.SharesRemote(info.Root, store.Remote(dir)) {
				add(p.Name, "remote", "fail", "notes remote is also a remote of the project")
			} else {
				add(p.Name, "remote", "ok", "")
			}
		}
		for _, k := range shadowChecks(c.Home, p.Name, p.Path) {
			add(k.Project, k.Name, k.Level, k.Detail)
		}
		for _, k := range adapterHealth(c.Home, p) {
			add(k.Project, k.Name, k.Level, k.Detail)
		}
		_ = filepath.WalkDir(wt, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() && d.Name() == ".git" {
				return filepath.SkipDir
			}
			if n := d.Name(); !d.IsDir() && (n == ".env" || strings.HasPrefix(n, ".env.")) {
				add(p.Name, "secrets", "warn", "env-like file in notes: "+n)
			}
			return nil
		})
	}
	return checks
}

func doctorReport(c *Ctx, checks []check) error {
	failed := 0
	var lines []string
	for _, k := range checks {
		if k.Level == "fail" {
			failed++
		}
		lines = append(lines, fmt.Sprintf("[%s] %s %s %s", k.Level, k.Project, k.Name, k.Detail))
	}
	c.Emit(checks, strings.Join(lines, "\n"))
	if failed > 0 {
		return Unsafe("doctor found %d problem(s)", failed)
	}
	return nil
}
