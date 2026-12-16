package cli

import (
	"errors"
	"fmt"
	"github.com/glincker/git-incognito/internal/fsx"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/adapter"
	"github.com/glincker/git-incognito/internal/policy"
	"github.com/glincker/git-incognito/internal/project"
)

func init() { commands["policy"] = cmdPolicy }

const policySchema = 1

const policyUsage = "usage: git incognito policy lint|explain|digest [--json]"

// loadedPolicy is the layered policy for the project containing cwd.
type loadedPolicy struct {
	Info    project.Info
	User    string
	Project string
	Layers  []*policy.Layer
	Eff     *policy.Effective
	Issues  []policy.Issue
}

func policyPaths(c *Ctx, info project.Info) (user, proj string) {
	return filepath.Join(c.Home, "incognito.toml"), filepath.Join(info.Root, ".incognito", "incognito.toml")
}

func loadPolicy(c *Ctx) (*loadedPolicy, error) {
	info := project.Detect(c.Cwd)
	lp := &loadedPolicy{Info: info}
	lp.User, lp.Project = policyPaths(c, info)
	for _, f := range []struct{ name, path string }{{"user", lp.User}, {"project", lp.Project}} {
		l, issues, err := policy.LoadFile(f.name, f.path)
		if err != nil {
			return nil, err
		}
		lp.Issues = append(lp.Issues, issues...)
		if l != nil {
			lp.Layers = append(lp.Layers, l)
		}
	}
	lp.Eff = policy.Merge(lp.Layers...)
	lc := policy.LintContext{}
	if info.IsGit {
		lc.SharesProjectRemote = func(r string) bool { return project.SharesRemote(info.Root, r) }
	}
	if ads, err := adapter.LoadAll(c.Home); err == nil {
		for _, a := range ads {
			lc.KnownAdapters = append(lc.KnownAdapters, a.ID)
		}
	}
	lp.Issues = append(lp.Issues, policy.Lint(lp.Eff, lp.Layers, lc)...)
	return lp, nil
}

func (lp *loadedPolicy) errorCount() int {
	n := 0
	for _, i := range lp.Issues {
		if i.Severity == policy.Error {
			n++
		}
	}
	return n
}

func cmdPolicy(c *Ctx, args []string) error {
	if len(args) == 0 {
		return errors.New(policyUsage)
	}
	if err := c.flags("policy " + args[0]).Parse(args[1:]); err != nil {
		return err
	}
	lp, err := loadPolicy(c)
	if err != nil {
		return err
	}
	switch args[0] {
	case "lint":
		return policyLint(c, lp)
	case "explain":
		return policyExplain(c, lp)
	case "digest":
		return policyDigest(c, lp)
	}
	return errors.New(policyUsage)
}

func policyLint(c *Ctx, lp *loadedPolicy) error {
	n := lp.errorCount()
	var b strings.Builder
	for _, i := range lp.Issues {
		b.WriteString(i.String() + "\n")
	}
	fmt.Fprintf(&b, "%d error(s), %d warning(s)", n, len(lp.Issues)-n)
	rep := map[string]any{"schema": policySchema, "ok": n == 0, "issues": nonNil(lp.Issues)}
	if n > 0 {
		rep["code"] = 1
	}
	c.Emit(rep, b.String())
	if n > 0 {
		return quietExit{ExitError}
	}
	return nil
}

func policyExplain(c *Ctx, lp *loadedPolicy) error {
	if lp.errorCount() > 0 {
		return fmt.Errorf("policy has %d error(s), run: git incognito policy lint", lp.errorCount())
	}
	var b strings.Builder
	for _, en := range lp.Eff.Sorted() {
		srcs := make([]string, len(en.Origins))
		for i, o := range en.Origins {
			srcs[i] = o.String()
		}
		fmt.Fprintf(&b, "%s = %s  (%s)", en.Key, en.Display, strings.Join(srcs, " + "))
		if en.Env != "" {
			fmt.Fprintf(&b, "  overridden by env %s=%s", en.Env, en.EnvValue)
		}
		b.WriteString("\n")
	}
	c.Emit(map[string]any{"schema": policySchema, "ok": true, "digest": lp.Eff.Digest(), "entries": lp.Eff.Sorted()}, strings.TrimRight(b.String(), "\n"))
	return nil
}

func digestPath(c *Ctx, name string) string {
	return filepath.Join(c.Home, "state", name+".policy.digest")
}

// storeDigest records the digest and reports the previous one, if any.
func storeDigest(c *Ctx, name, digest string) (prev string, err error) {
	if err := project.ValidName(name); err != nil {
		return "", err
	}
	p := digestPath(c, name)
	if b, err := os.ReadFile(p); err == nil {
		prev = strings.TrimSpace(string(b))
	}
	if prev == digest {
		return prev, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return prev, err
	}
	return prev, fsx.WriteFileAtomic(p, []byte(digest+"\n"), 0o644)
}

func policyDigest(c *Ctx, lp *loadedPolicy) error {
	if lp.errorCount() > 0 {
		return fmt.Errorf("policy has %d error(s), run: git incognito policy lint", lp.errorCount())
	}
	d := lp.Eff.Digest()
	prev, err := storeDigest(c, lp.Info.Name, d)
	if err != nil {
		return err
	}
	changed := prev != "" && prev != d
	text := d
	switch {
	case changed:
		text += "\nchanged since " + prev
	case prev == "":
		text += "\nfirst digest stored"
	}
	c.Emit(map[string]any{"schema": policySchema, "ok": true, "digest": d, "previous": prev, "changed": changed, "version": lp.Eff.Str("version")}, text)
	return nil
}
