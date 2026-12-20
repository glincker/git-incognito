package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/glincker/git-incognito/internal/adapter"
	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/registry"
	"github.com/glincker/git-incognito/internal/syncer"
)

// Fix statuses. "report" means the problem is real but the tool will not touch
// it, so a human decides.
const (
	fixPlanned = "planned"
	fixApplied = "applied"
	fixFailed  = "failed"
	fixReport  = "report"
)

type fixAction struct {
	Project string `json:"project,omitempty"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Detail  string `json:"detail,omitempty"`
	Backup  string `json:"backup,omitempty"`
}

// doctorFix plans every repair, and runs them only when apply is true. It never
// deletes notes: files it replaces are copied to a backup folder first.
func doctorFix(c *Ctx, reg *registry.Registry, apply bool) error {
	bdir := filepath.Join(c.Home, "doctor-backups", time.Now().UTC().Format("20060102T150405Z"))
	fx := &fixer{c: c, apply: apply, bdir: bdir}
	if err := git.MinVersionOK(); err != nil {
		fx.report("", "git-version", err.Error())
	}
	for _, p := range reg.Projects {
		fx.project(p)
	}
	checks := doctorChecks(c, reg)
	failed := 0
	for _, k := range checks {
		if k.Level == "fail" {
			failed++
		}
	}
	var lines []string
	for _, a := range fx.actions {
		line := fmt.Sprintf("[%s] %s %s %s", a.Status, a.Project, a.Name, a.Detail)
		if a.Backup != "" {
			line += " (backup: " + a.Backup + ")"
		}
		lines = append(lines, line)
	}
	if len(fx.actions) == 0 {
		lines = append(lines, "nothing to fix")
	}
	if !apply {
		lines = append(lines, "dry run: nothing was changed, run: git incognito doctor --fix")
	}
	if apply {
		for _, k := range checks {
			if k.Level != "ok" {
				lines = append(lines, fmt.Sprintf("[%s] %s %s %s", k.Level, k.Project, k.Name, k.Detail))
			}
		}
	}
	acts := fx.actions
	if acts == nil {
		acts = []fixAction{}
	}
	c.Emit(map[string]any{"dry_run": !apply, "fixes": acts, "checks": checks}, strings.Join(lines, "\n"))
	for _, a := range fx.actions {
		if a.Status == fixFailed {
			return fmt.Errorf("doctor --fix: %s failed for %s: %s", a.Name, a.Project, a.Detail)
		}
	}
	if apply && failed > 0 {
		return Unsafe("doctor found %d problem(s) that need a human", failed)
	}
	return nil
}

type fixer struct {
	c       *Ctx
	apply   bool
	bdir    string
	actions []fixAction
}

func (f *fixer) report(proj, name, detail string) {
	f.actions = append(f.actions, fixAction{Project: proj, Name: name, Status: fixReport, Detail: detail})
}

// do records one repair. fn runs only when applying.
func (f *fixer) do(proj, name, detail string, backups []string, fn func() error) {
	a := fixAction{Project: proj, Name: name, Status: fixPlanned, Detail: detail}
	if f.apply {
		var saved []string
		for _, src := range backups {
			dst, err := f.backup(proj, src)
			if err != nil {
				a.Status, a.Detail = fixFailed, "backup failed, nothing changed: "+err.Error()
				f.actions = append(f.actions, a)
				return
			}
			if dst != "" {
				saved = append(saved, dst)
			}
		}
		a.Backup = strings.Join(saved, ", ")
		if err := fn(); err != nil {
			a.Status, a.Detail = fixFailed, err.Error()
		} else {
			a.Status = fixApplied
		}
	}
	f.actions = append(f.actions, a)
}

// backup copies a regular file under the backup folder (0700 dirs, 0600
// files). Missing files and symlinks are skipped, never followed.
func (f *fixer) backup(proj, src string) (string, error) {
	st, err := os.Lstat(src)
	if err != nil || !st.Mode().IsRegular() {
		return "", nil
	}
	dir := filepath.Join(f.bdir, proj)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	dst := filepath.Join(dir, filepath.Base(filepath.Dir(src))+"-"+filepath.Base(src))
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return "", err
	}
	return dst, out.Close()
}

func (f *fixer) project(p registry.Project) {
	if err := checkEntry(p); err != nil {
		f.report(p.Name, "entry", err.Error())
		return
	}
	if _, err := os.Stat(p.Path); err != nil {
		f.report(p.Name, "path", "project folder is missing: "+p.Path+". Nothing was removed; run: git incognito unlink, or restore the folder")
		return
	}
	info := project.Detect(p.Path)
	wt := notesDirOf(p)
	if !notesLinked(p) {
		f.report(p.Name, "linked", ".incognito is not a notes worktree, run: git incognito restore")
		return
	}
	f.staleLock(p)
	f.staleJournal(p, wt)
	if info.IsGit {
		if project.PointerTracked(info.Root) {
			f.report(p.Name, "pointer-tracked", "CLAUDE.local.md is tracked by the project repo, untrack it yourself")
		}
		if out, _ := git.Run(p.Path, "ls-files", ".incognito"); out != "" {
			f.report(p.Name, "untracked", ".incognito files are tracked by the project repo, untrack them yourself")
		}
		f.excludes(p, info)
		f.hooks(p, info)
	}
	f.index(p, wt)
	f.adapterLinks(p)
}

// adapterLinks repairs broken managed links only. Hand-edited and tracked
// files are reported by doctor and never touched.
func (f *fixer) adapterLinks(p registry.Project) {
	ap, m, mpath, on, err := adapterState(f.c.Home, p)
	if err != nil {
		return
	}
	var todo []adapter.Finding
	for _, fd := range adapter.Diagnose(ap, m, on) {
		if fd.Check == adapter.CheckLinks && fd.Repair != "" {
			todo = append(todo, fd)
		}
	}
	if len(todo) == 0 {
		return
	}
	f.do(p.Name, adapter.CheckLinks, fmt.Sprintf("repair %d broken managed link(s)", len(todo)), []string{mpath}, func() error {
		cur, err := adapter.LoadManifest(mpath)
		if err != nil {
			return err
		}
		for _, fd := range todo {
			if err := adapter.Repair(ap, cur, fd); err != nil {
				return err
			}
		}
		return cur.Save(mpath)
	})
}

func (f *fixer) excludes(p registry.Project, info project.Info) {
	lines := project.ExcludeLines(info.Rel)
	if project.Excluded(info.Root, lines[0]) {
		return
	}
	var bk []string
	if ex, err := git.Run(info.Root, "rev-parse", "--git-path", "info/exclude"); err == nil {
		if !filepath.IsAbs(ex) {
			ex = filepath.Join(info.Root, ex)
		}
		bk = append(bk, ex)
	}
	f.do(p.Name, "excluded", "add "+lines[0]+" to the shared info/exclude", bk, func() error {
		return project.AddExclude(info.Root, lines...)
	})
}

func (f *fixer) hooks(p registry.Project, info project.Info) {
	if project.GuardHookState(info.Root) == project.HookOK {
		return
	}
	var bk []string
	if dir, err := git.Run(info.Root, "rev-parse", "--git-path", "hooks"); err == nil {
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(info.Root, dir)
		}
		bk = []string{filepath.Join(dir, "pre-commit"), filepath.Join(dir, "pre-push")}
	}
	f.do(p.Name, "guard-hooks", "reinstall the pre-commit and pre-push guards", bk, func() error {
		return project.InstallGuard(info.Root, guardBin())
	})
}

func (f *fixer) index(p registry.Project, wt string) {
	ip := guard.IndexPath(f.c.Home, p.Name)
	if guard.State(ip, wt) == guard.StateFresh {
		return
	}
	keyed := envvar.Get(guard.EnvKeyed) != "0"
	f.do(p.Name, "guard-index", "rebuild the fingerprint index", []string{ip}, func() error {
		_, _, err := guard.Rebuild(ip, wt, keyed, false)
		return err
	})
}

// staleJournal handles a merge journal with no merge in progress. A journal
// that goes with a live merge is left alone, a human is resolving it.
func (f *fixer) staleJournal(p registry.Project, wt string) {
	gd, err := git.Run(wt, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return
	}
	jp := filepath.Join(gd, "gi-merge-journal.json")
	if _, err := os.Lstat(jp); err != nil {
		return
	}
	if syncer.Merging(wt) {
		f.report(p.Name, "merge-journal", "a merge is in progress, resolve it, then run: git incognito sync")
		return
	}
	f.do(p.Name, "merge-journal", "remove a merge journal left by a crashed sync (no merge is running)", []string{jp}, func() error {
		_ = os.Remove(jp + ".tmp")
		return os.Remove(jp)
	})
}

// staleLock removes a per-project sync lock whose owner is gone or whose age
// is past the stale limit, the same test sync itself applies.
func (f *fixer) staleLock(p registry.Project) {
	lp := filepath.Join(f.c.Home, "state", p.Name+".lock")
	st, err := os.Lstat(lp)
	if err != nil || !st.Mode().IsRegular() {
		return
	}
	dead := false
	if b, err := os.ReadFile(lp); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 0 {
			if pr, err := os.FindProcess(pid); err == nil {
				dead = errors.Is(pr.Signal(syscall.Signal(0)), syscall.ESRCH)
			}
		}
	}
	if !dead && time.Since(st.ModTime()) <= syncer.LockStaleFromEnv() {
		return
	}
	f.do(p.Name, "sync-lock", "remove a sync lock left by a dead or timed-out run", nil, func() error {
		return os.Remove(lp)
	})
}
