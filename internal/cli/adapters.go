package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/glincker/git-incognito/internal/adapter"
	"github.com/glincker/git-incognito/internal/project"
)

func init() { commands["adapters"] = cmdAdapters }

type toolFlag []string

func (t *toolFlag) String() string     { return strings.Join(*t, ",") }
func (t *toolFlag) Set(v string) error { *t = append(*t, v); return nil }

const adaptersUsage = "usage: git incognito adapters list|apply|status|remove|layout|validate <file.toml>|schema|scaffold devcontainer <name> [--tool id] [--dry-run] [--keep-agents-md=false] [--json]"

func cmdAdapters(c *Ctx, args []string) error {
	if len(args) == 0 {
		return errors.New(adaptersUsage)
	}
	switch args[0] {
	case "list":
		return adaptersList(c)
	case "layout":
		return adaptersLayout(c)
	case "scaffold":
		return adaptersScaffold(c, args[1:])
	case "validate":
		return adaptersValidate(c, args[1:])
	case "schema":
		return adaptersSchema(c, args[1:])
	case "apply", "status", "remove":
		return adaptersProject(c, args[0], args[1:])
	}
	return errors.New(adaptersUsage)
}

func adaptersLayout(c *Ctx) error {
	var b strings.Builder
	for _, l := range adapter.Layout {
		fmt.Fprintf(&b, "%-26s %s\n", l.Path, l.Purpose)
	}
	c.Emit(map[string]any{"schema": adapter.SchemaVersion, "ok": true, "layout": adapter.Layout}, strings.TrimRight(b.String(), "\n"))
	return nil
}

func adaptersList(c *Ctx) error {
	ads, err := adapter.LoadAll(c.Home)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, a := range ads {
		fmt.Fprintf(&b, "%-10s %-13s %s (%s)\n", a.ID, a.Status, a.Name, a.Origin)
	}
	c.Emit(map[string]any{"schema": adapter.SchemaVersion, "ok": true, "adapters": ads}, strings.TrimRight(b.String(), "\n"))
	return nil
}

// selectAdapters defaults to stable adapters; experimental ones need --tool.
func selectAdapters(ads []adapter.Adapter, tools []string) ([]adapter.Adapter, error) {
	if len(tools) == 0 {
		var out []adapter.Adapter
		for _, a := range ads {
			if a.Status == adapter.Stable {
				out = append(out, a)
			}
		}
		return out, nil
	}
	var out []adapter.Adapter
	for _, id := range tools {
		found := false
		for _, a := range ads {
			if a.ID == id {
				out = append(out, a)
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown adapter %q, see: git incognito adapters list", id)
		}
	}
	return out, nil
}

func adaptersProject(c *Ctx, sub string, args []string) error {
	fs := c.flags("adapters " + sub)
	var tools toolFlag
	fs.Var(&tools, "tool", "adapter id (repeatable)")
	dry := fs.Bool("dry-run", false, "show the plan, write nothing")
	keep := fs.Bool("keep-agents-md", true, "import a tracked AGENTS.md from the claude block")
	auditHook := fs.Bool("audit-hook", false, "apply only: add the opt-in Claude Code audit hook to the project settings")
	auditSettings := fs.String("settings", "", "with --audit-hook: settings file (default .claude/settings.local.json in the project)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if sub != "apply" && !*keep {
		return errors.New("--keep-agents-md only applies to apply")
	}
	if *auditHook && sub != "apply" {
		return errors.New("--audit-hook only applies to apply")
	}
	if *dry && sub != "apply" {
		return errors.New("--dry-run only applies to apply")
	}
	reg, err := loadRegistry(c)
	if err != nil {
		return err
	}
	ts, err := targets(c, reg, false)
	if err != nil {
		return err
	}
	pr := ts[0]
	if err := checkEntry(pr); err != nil {
		return err
	}
	info := project.Detect(pr.Path)
	p := adapter.Project{Root: pr.Path, Notes: filepath.Join(pr.Path, ".incognito"), IsGit: info.IsGit, NoAgentsImport: !*keep}
	if fi, err := os.Stat(p.Notes); err != nil || !fi.IsDir() {
		return fmt.Errorf("notes folder missing, run: git incognito link")
	}
	mpath := filepath.Join(c.Home, "state", pr.Name+".adapters.json")
	m, err := adapter.LoadManifest(mpath)
	if err != nil {
		return err
	}
	ads, err := adapter.LoadAll(c.Home)
	if err != nil {
		return err
	}
	sel, err := selectAdapters(ads, tools)
	if err != nil {
		return err
	}
	ids := make([]string, len(sel))
	for i, a := range sel {
		ids[i] = a.ID
	}
	switch sub {
	case "apply":
		if err := adaptersApply(c, p, m, mpath, sel, ids, *dry); err != nil || !*auditHook {
			return err
		}
		return installAuditHook(c, p.Root, *auditSettings, *dry)
	case "remove":
		return adaptersRemove(c, p, m, mpath, tools)
	}
	return adaptersStatus(c, p, m, pr.Name)
}

func adaptersApply(c *Ctx, p adapter.Project, m *adapter.Manifest, mpath string, sel []adapter.Adapter, ids []string, dry bool) error {
	items, err := adapter.Plan(p, sel, m)
	if err != nil {
		var se *adapter.SizeError
		if errors.As(err, &se) {
			return Unsafe("%v", err)
		}
		return err
	}
	bad := adapter.Conflicts(items)
	rep := map[string]any{"schema": adapter.SchemaVersion, "ok": len(bad) == 0, "dry_run": dry, "items": nonNil(items)}
	if len(bad) > 0 {
		rep["code"] = 2
		c.Emit(rep, planText(items)+"\nrefused: nothing was written")
		return quietExit{ExitUnsafe}
	}
	var pruned []adapter.Removal
	if !dry {
		if err := adapter.Apply(p, items, m); err != nil {
			// Keep the record of what was already created so a rerun does not see it as unmanaged.
			_ = m.Save(mpath)
			var le *adapter.LinkError
			if errors.As(err, &le) {
				return Unsafe("%v", err)
			}
			return err
		}
		if pruned, err = adapter.PruneStale(p, m, items, ids); err != nil {
			return err
		}
		if err := m.Save(mpath); err != nil {
			return err
		}
	}
	rep["removed"] = pruned
	text := planText(items)
	if text == "" {
		text = "nothing to apply, add notes under prompts/, skills/ or rules/ (see: git incognito adapters layout)"
	}
	c.Emit(rep, text)
	return nil
}

func adaptersRemove(c *Ctx, p adapter.Project, m *adapter.Manifest, mpath string, tools []string) error {
	res, err := adapter.Remove(p, m, tools)
	if err != nil {
		return err
	}
	if err := m.Save(mpath); err != nil {
		return err
	}
	var b strings.Builder
	for _, r := range res {
		fmt.Fprintf(&b, "%-8s %s %s\n", r.Action, r.Path, r.Reason)
	}
	c.Emit(map[string]any{"schema": adapter.SchemaVersion, "ok": true, "removed": nonNil(res)}, strings.TrimRight(b.String(), " \n"))
	return nil
}

func adaptersStatus(c *Ctx, p adapter.Project, m *adapter.Manifest, name string) error {
	rows := adapter.Status(p, m)
	var b strings.Builder
	unsafe := false
	for _, r := range rows {
		if r.State != "ok" {
			unsafe = true
		}
		fmt.Fprintf(&b, "%-9s %-8s %s\n", r.State, r.Adapter, r.Path)
	}
	rep := map[string]any{"schema": adapter.SchemaVersion, "ok": !unsafe, "entries": nonNil(rows)}
	if unsafe {
		rep["code"] = 2
	}
	text := strings.TrimRight(b.String(), "\n")
	if text == "" {
		text = "no managed targets"
	}
	var sh []check
	for _, k := range shadowChecks(c.Home, name, p.Root) {
		if k.Level != "ok" {
			sh = append(sh, k)
			text += "\n" + k.Level + " " + k.Name + " " + k.Detail
		}
	}
	rep["shadowing"] = nonNil(sh)
	c.Emit(rep, text)
	if unsafe {
		return quietExit{ExitUnsafe}
	}
	return nil
}

func planText(items []adapter.Item) string {
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "%-9s %-8s %s %s\n", it.Action, it.Adapter, it.Path, it.Reason)
	}
	return strings.TrimRight(b.String(), " \n")
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

const devcontainerStarter = "{\n  \"name\": \"%s\",\n  \"image\": \"mcr.microsoft.com/devcontainers/base:ubuntu\"\n}\n"

func validScaffoldName(n string) bool {
	if n == "" || n[0] == '.' || n[0] == '-' {
		return false
	}
	for _, r := range n {
		ok := r == '-' || r == '_' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !ok {
			return false
		}
	}
	return true
}

// adaptersScaffold writes a starter devcontainer.json into the notes folder
// and never overwrites an existing file.
func adaptersScaffold(c *Ctx, args []string) error {
	const usage = "usage: git incognito adapters scaffold devcontainer <name> [--json]"
	fs := c.flags("adapters scaffold")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 2 || rest[0] != "devcontainer" {
		return errors.New(usage)
	}
	name := rest[1]
	if !validScaffoldName(name) {
		return fmt.Errorf("invalid name %q: use letters, digits, dash, underscore or dot, not starting with dot or dash", name)
	}
	reg, err := loadRegistry(c)
	if err != nil {
		return err
	}
	ts, err := targets(c, reg, false)
	if err != nil {
		return err
	}
	pr := ts[0]
	if err := checkEntry(pr); err != nil {
		return err
	}
	notes := filepath.Join(pr.Path, ".incognito")
	if fi, err := os.Stat(notes); err != nil || !fi.IsDir() {
		return fmt.Errorf("notes folder missing, run: git incognito link")
	}
	dir := filepath.Join(notes, "devcontainer", name)
	for _, d := range []string{filepath.Join(notes, "devcontainer"), dir} {
		if fi, err := os.Lstat(d); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			return Unsafe("%s is a symlink, refusing to write through it", d)
		}
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	file := filepath.Join(dir, "devcontainer.json")
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return Unsafe("%s already exists, not overwriting", file)
		}
		return err
	}
	if _, err := fmt.Fprintf(f, devcontainerStarter, name); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	rel := ".incognito/devcontainer/" + name + "/devcontainer.json"
	c.Emit(map[string]any{"schema": adapter.SchemaVersion, "ok": true, "path": rel},
		"wrote "+rel+"\nnext: git incognito adapters apply --tool devcontainer")
	return nil
}

var errLineRe = regexp.MustCompile(`:(\d+):`)

// adaptersValidate runs a user adapter file through the same parser LoadAll uses.
func adaptersValidate(c *Ctx, args []string) error {
	fs := c.flags("adapters validate")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: git incognito adapters validate <file.toml> [--json]")
	}
	file := fs.Arg(0)
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	a, err := adapter.Parse(file, data, "user")
	if err != nil {
		if !c.JSON {
			return err
		}
		rep := map[string]any{"schema": adapter.SchemaVersion, "ok": false, "file": file, "error": err.Error(), "code": ExitError}
		if m := errLineRe.FindStringSubmatch(err.Error()); m != nil {
			n, _ := strconv.Atoi(m[1])
			rep["line"] = n
		}
		c.Emit(rep, "")
		return quietExit{ExitError}
	}
	c.Emit(map[string]any{"schema": adapter.SchemaVersion, "ok": true, "file": file, "adapter": a},
		fmt.Sprintf("ok %s (%s, %d targets)", file, a.ID, len(a.Targets)))
	return nil
}

// adaptersSchema prints the JSON Schema for adapter files, always as JSON.
func adaptersSchema(c *Ctx, args []string) error {
	fs := c.flags("adapters schema")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: git incognito adapters schema")
	}
	b, err := adapter.SchemaJSON()
	if err != nil {
		return err
	}
	_, err = c.Out.Write(b)
	return err
}
