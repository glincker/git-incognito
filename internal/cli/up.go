package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/policy"
	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/provider"
	"github.com/glincker/git-incognito/internal/registry"
	"github.com/glincker/git-incognito/internal/store"
)

func init() { commands["up"] = cmdUp }

// upStep is one line of the plan or of the result.
type upStep struct {
	Name   string `json:"name"`
	Action string `json:"action"` // todo, done, ok (nothing to do) or skip
	Detail string `json:"detail,omitempty"`
}

type upRunner struct {
	c      *Ctx
	sub    *Ctx // same state, output discarded, cwd at the project root
	info   project.Info
	dry    bool
	remote string
	lp     *loadedPolicy
	steps  []upStep
}

func cmdUp(c *Ctx, args []string) error {
	fs := c.flags("up")
	dry := fs.Bool("dry-run", false, "print the plan, change nothing")
	remote := fs.String("remote", "", "private remote for the store (default: store.remote from the policy)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	info := project.Detect(c.Cwd)
	if err := project.ValidName(info.Name); err != nil {
		return err
	}
	sub := *c
	sub.Out, sub.JSON, sub.Cwd = io.Discard, false, info.Root
	r := &upRunner{c: c, sub: &sub, info: info, dry: *dry, remote: *remote}
	if err := r.run(); err != nil {
		return err
	}
	return r.report()
}

func (r *upRunner) add(name, action, detail string) {
	r.steps = append(r.steps, upStep{name, action, detail})
}

// step records a todo in dry-run, or runs fn and records the outcome.
func (r *upRunner) step(name, detail string, needed bool, fn func() error) error {
	switch {
	case !needed:
		r.add(name, "ok", detail)
	case r.dry:
		r.add(name, "todo", detail)
	default:
		if err := fn(); err != nil {
			r.add(name, "error", err.Error())
			return fmt.Errorf("%s: %w", name, err)
		}
		r.add(name, "done", detail)
	}
	return nil
}

func (r *upRunner) reload() error {
	lp, err := loadPolicy(r.sub)
	if err != nil {
		return err
	}
	if n := lp.errorCount(); n > 0 {
		return Unsafe("policy has %d error(s), run: git incognito policy lint", n)
	}
	r.lp = lp
	return nil
}

func (r *upRunner) run() error {
	if err := r.reload(); err != nil {
		return err
	}
	if err := r.ensureStore(); err != nil {
		return err
	}
	if err := r.ensureLink(); err != nil {
		return err
	}
	// The project policy lives in the notes tree, so it can only appear after
	// the link or restore above.
	if err := r.reload(); err != nil {
		return err
	}
	restoreEnv := applyPolicyEnv(r.lp.Eff)
	defer restoreEnv()
	steps := []func() error{r.ensureGuardRules, r.adoptFolders, r.applyAdapters, r.installHooks, r.buildIndex, r.stampDigest}
	for _, s := range steps {
		if err := s(); err != nil {
			return err
		}
	}
	return nil
}

// applyPolicyEnv exports policy thresholds the guard reads from the
// environment, never overriding a variable the user already set.
func applyPolicyEnv(e *policy.Effective) func() {
	var set []string
	for k, v := range e.Env() {
		if os.Getenv(k) == "" {
			if os.Setenv(k, v) == nil {
				set = append(set, k)
			}
		}
	}
	return func() {
		for _, k := range set {
			_ = os.Unsetenv(k)
		}
	}
}

func (r *upRunner) remoteURL() string {
	if r.remote != "" {
		return r.remote
	}
	return r.lp.Eff.Str("store.remote")
}

func (r *upRunner) storeDir() string {
	if r.lp.Eff.Str("store.mode") == "dedicated" {
		return store.DedicatedDir(r.c.Home, r.info.Name)
	}
	return store.CentralDir(r.c.Home)
}

func (r *upRunner) ensureStore() error {
	dir := r.storeDir()
	remote := r.remoteURL()
	if store.Exists(dir) {
		if have := store.Remote(dir); remote != "" && have != "" && have != remote {
			return Unsafe("the store at %s uses remote %s, the policy names %s", dir, have, remote)
		}
		r.add("store", "ok", dir)
		return nil
	}
	if remote == "" {
		return errors.New("no store yet and no remote: set store.remote in the policy or pass --remote <url>")
	}
	if err := store.CheckRemote(remote); err != nil {
		return err
	}
	if err := provider.CheckPrivate(remote); err != nil {
		return Unsafe("%v", err)
	}
	if r.info.IsGit && project.SharesRemote(r.info.Root, remote) {
		return Unsafe("notes remote %s is also a remote of this project", remote)
	}
	restore := remoteHasBranches(remote)
	detail := "create " + dir
	if restore {
		detail = "restore " + dir + " from the private remote"
	}
	return r.step("store", detail, true, func() error {
		switch {
		case restore:
			return store.Clone(dir, remote)
		case r.lp.Eff.Str("store.mode") == "dedicated":
			return nil // link creates a dedicated store
		}
		return store.Init(dir, remote, "registry.yml", "version: 1\nprojects: []\n")
	})
}

func remoteHasBranches(remote string) bool {
	out, err := git.Run("", "ls-remote", "--heads", "--", remote)
	return err == nil && out != ""
}

func (r *upRunner) linked() (*registry.Project, bool) {
	reg, err := loadRegistry(r.sub)
	if err != nil {
		return nil, false
	}
	for i := range reg.Projects {
		p := reg.Projects[i]
		if p.Path == r.info.Root && checkEntry(p) == nil && notesLinked(p) {
			return &p, true
		}
	}
	return nil, false
}

func (r *upRunner) ensureLink() error {
	_, ok := r.linked()
	mode := r.lp.Eff.Str("store.mode")
	return r.step("link", "link "+r.info.Name+" ("+mode+" store)", !ok, func() error {
		o := linkOpts{Store: mode, Guard: r.info.IsGit}
		if mode == "dedicated" {
			o.Remote = r.remoteURL()
		}
		_, err := linkProject(r.sub, o)
		return err
	})
}

func (r *upRunner) ensureGuardRules() error {
	block, words := r.lp.Eff.GuardBlock(), r.lp.Eff.List("guard.words")
	p, ok := r.linked()
	missing := !ok && (len(block) > 0 || len(words) > 0)
	if ok {
		missing = !subset(block, p.Guard.Block) || !subset(words, p.Guard.Words)
	}
	return r.step("guard-rules", fmt.Sprintf("%d block globs, %d words", len(block), len(words)), missing, func() error {
		reg, err := loadRegistry(r.sub)
		if err != nil {
			return err
		}
		row := reg.Find(r.info.Name)
		if row == nil {
			return errors.New("project is not linked")
		}
		row.Guard.Block = union(row.Guard.Block, block)
		row.Guard.Words = union(row.Guard.Words, words)
		if err := reg.Save(store.RegistryPath(r.c.Home)); err != nil {
			return err
		}
		return store.CommitRegistry(store.CentralDir(r.c.Home), "chore: guard rules for "+r.info.Name)
	})
}

func subset(want, have []string) bool {
	for _, w := range want {
		if !slices.Contains(have, w) {
			return false
		}
	}
	return true
}

func union(a, b []string) []string {
	out := slices.Clone(a)
	for _, v := range b {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func (r *upRunner) adoptFolders() error {
	for _, rel := range r.lp.Eff.List("private.adopt") {
		abs := filepath.Join(r.info.Root, filepath.FromSlash(rel))
		fi, err := os.Lstat(abs)
		present := err == nil && fi.IsDir()
		if r.lp.Eff.Str("store.mode") == "dedicated" && present {
			r.add("adopt "+rel, "skip", "adopt works with the central store only")
			continue
		}
		err = r.step("adopt "+rel, "copy to the private tree, push, then remove the original", present, func() error {
			return cmdAdopt(r.sub, []string{abs})
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *upRunner) applyAdapters() error {
	tools := r.lp.Eff.Tools()
	if len(tools) == 0 {
		r.add("adapters", "skip", "adapters.enable is empty")
		return nil
	}
	_, ok := r.linked()
	if !ok && !r.dry {
		return errors.New("project is not linked")
	}
	args := []string{"apply"}
	for _, t := range tools {
		args = append(args, "--tool", t)
	}
	return r.step("adapters", "apply "+strings.Join(tools, ", ")+" (rerun is a no-op)", true, func() error {
		if err := cmdAdapters(r.sub, args); err != nil {
			var q quietExit
			if errors.As(err, &q) {
				return Unsafe("adapters refused to write, see: git incognito adapters apply --dry-run")
			}
			return err
		}
		return nil
	})
}

func (r *upRunner) installHooks() error {
	if !r.info.IsGit {
		r.add("hooks", "skip", "not a git repository")
		return nil
	}
	return r.step("hooks", "install pre-commit and pre-push guards", project.GuardHookState(r.info.Root) != project.HookOK, func() error {
		return project.InstallGuard(r.info.Root, guardBin())
	})
}

func (r *upRunner) buildIndex() error {
	p, ok := r.linked()
	stale := true
	if ok {
		stale = guard.State(guard.IndexPath(r.c.Home, p.Name), notesDirOf(*p)) != guard.StateFresh
	}
	return r.step("index", "build the guard fingerprint index", stale, func() error {
		return cmdGuard(r.sub, []string{"index"})
	})
}

func (r *upRunner) stampDigest() error {
	d := r.lp.Eff.Digest()
	prev := ""
	if b, err := os.ReadFile(digestPath(r.c, r.info.Name)); err == nil {
		prev = strings.TrimSpace(string(b))
	}
	return r.step("policy-digest", "sha256:"+d[:12], prev != d, func() error {
		_, err := storeDigest(r.c, r.info.Name, d)
		return err
	})
}

func (r *upRunner) report() error {
	var b strings.Builder
	head := "up"
	if r.dry {
		head = "up plan (dry run, nothing written)"
	}
	b.WriteString(head + "\n")
	for _, s := range r.steps {
		fmt.Fprintf(&b, "  %-5s %-22s %s\n", s.Action, s.Name, s.Detail)
	}
	r.c.Emit(map[string]any{
		"schema": policySchema, "ok": true, "dry_run": r.dry, "project": r.info.Name,
		"digest": r.lp.Eff.Digest(), "steps": nonNil(r.steps),
	}, strings.TrimRight(b.String(), "\n"))
	return nil
}
