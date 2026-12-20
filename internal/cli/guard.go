package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/glincker/git-incognito/internal/audit"
	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/fsx"
	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/project"
	"github.com/glincker/git-incognito/internal/registry"
	"github.com/glincker/git-incognito/internal/store"
)

func init() { commands["guard"] = cmdGuard }

const zeroSHA = "0000000000000000000000000000000000000000"

func guardBin() string {
	if bin, err := os.Executable(); err == nil {
		return bin
	}
	return "git-incognito"
}

func cmdGuard(c *Ctx, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: git incognito guard <check|scan|baseline|index|install|airlock|block|words> ...")
	}
	switch args[0] {
	case "check":
		return guardCheck(c, args[1:])
	case "scan":
		return guardScan(c, args[1:])
	case "baseline":
		return guardBaseline(c, args[1:])
	case "index":
		return guardIndex(c, args[1:])
	case "install":
		return guardInstall(c, args[1:])
	case "airlock":
		return guardAirlock(c, args[1:])
	case "block":
		return guardList(c, "block", args[1:])
	case "words":
		return guardList(c, "words", args[1:])
	}
	return fmt.Errorf("unknown guard command %q", args[0])
}

// linkedProject finds the registry row for the repo containing cwd, or nil.
func linkedProject(c *Ctx, info project.Info) (*registry.Registry, *registry.Project, error) {
	reg, err := loadRegistry(c)
	if err != nil {
		return nil, nil, err
	}
	for _, cand := range info.Candidates() {
		for i := range reg.Projects {
			if reg.Projects[i].Path == cand {
				if err := checkEntry(reg.Projects[i]); err != nil {
					return reg, nil, err
				}
				return reg, &reg.Projects[i], nil
			}
		}
	}
	return reg, nil, nil
}

func notesDirOf(p registry.Project) string { return filepath.Join(p.Path, ".incognito") }

func notesLinked(p registry.Project) bool {
	_, err := os.Stat(filepath.Join(notesDirOf(p), ".git"))
	return err == nil
}

// refreshGuardIndex is best effort: sync must not fail because of the index.
func refreshGuardIndex(c *Ctx, p registry.Project) {
	if checkEntry(p) != nil || !notesLinked(p) {
		return
	}
	_, _, _ = guard.Refresh(guard.IndexPath(c.Home, p.Name), notesDirOf(p))
}

func guardCheck(c *Ctx, args []string) error {
	fs := c.flags("guard check")
	staged := fs.Bool("staged", false, "scan the staged changes (default)")
	rng := fs.String("range", "", "scan commits in <base>..<head>")
	stdin := fs.Bool("stdin", false, "scan text from stdin (content rules only)")
	kind := fs.String("kind", guard.TextKindText, "stdin text kind: text|commit-msg|pr-body|command")
	sarif := fs.String("sarif", "", "also write a SARIF 2.1.0 log to this file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *stdin {
		if *staged || *rng != "" {
			return errors.New("--stdin cannot be combined with --staged or --range")
		}
		return guardCheckStdin(c, *kind)
	}
	if *staged && *rng != "" {
		return errors.New("use either --staged or --range, not both")
	}
	rep, err := buildGuardReport(c, project.Detect(c.Cwd), *rng)
	if err != nil {
		return err
	}
	if err := writeSARIFFile(*sarif, rep); err != nil {
		return err
	}
	return emitReport(c, rep)
}

// buildGuardReport scans staged changes, or commits in rng when set. It
// never writes project files; at most it refreshes the fingerprint index.
func buildGuardReport(c *Ctx, info project.Info, rng string) (guard.Report, error) {
	return buildGuardReportOpt(c, info, rng, true)
}

// buildGuardReportOpt is buildGuardReport with the baseline optional. Receipts
// and the baseline command need every finding, so they pass false.
func buildGuardReportOpt(c *Ctx, info project.Info, rng string, useBaseline bool) (guard.Report, error) {
	if !info.IsGit {
		return guard.Report{}, errors.New("guard check must run inside a git repository")
	}
	_, p, err := linkedProject(c, info)
	if err != nil {
		return guard.Report{}, err
	}
	sc := &guard.Scanner{Th: guard.ThresholdsFromEnv(), Locate: true}
	rep := guard.Report{Schema: guard.ReportSchema, Mode: "staged", Index: "none", Findings: []guard.Finding{}}
	if p != nil {
		sc.Block, sc.Words = p.Guard.Block, p.Guard.Words
		sc.Managed = []string{"CLAUDE.local.md"}
		if notesLinked(*p) {
			ix, rebuilt, err := guard.Refresh(guard.IndexPath(c.Home, p.Name), notesDirOf(*p))
			if err != nil {
				return rep, err
			}
			sc.Idx = ix
			rep.Index = guard.StateFresh
			if rebuilt {
				rep.Index = "rebuilt"
			}
		}
	}
	var found []guard.Finding
	if rng == "" {
		found, err = scanStaged(info.Root, sc)
	} else {
		rep.Mode = "range"
		found, err = scanRange(info.Root, sc, rng)
	}
	if err != nil {
		return rep, err
	}
	found = guard.Stamp(found)
	if useBaseline && p != nil {
		bl, err := guard.LoadBaseline(guard.BaselinePath(c.Home, p.Name))
		if err != nil {
			return rep, err
		}
		found, rep.Suppressed = bl.Filter(found)
	}
	rep.Findings = append(rep.Findings, found...)
	rep.OK = len(rep.Findings) == 0
	rep.Allowed = sc.Allowed
	if useBaseline && p != nil {
		logGuardAllows(c, p.Name, sc.Allowed)
	}
	return rep, nil
}

// logGuardAllows records each honoured inline marker, best effort.
func logGuardAllows(c *Ctx, name string, allowed []guard.Allowed) {
	for _, a := range allowed {
		rel := filepath.ToSlash(a.Path)
		if a.Line > 0 {
			rel += ":" + strconv.Itoa(a.Line)
		}
		_, _ = audit.Append(audit.Path(c.Home, name), audit.Record{Actor: "guard", Action: audit.ActionGuardAllow, Path: rel})
	}
}

func emitReport(c *Ctx, rep guard.Report) error {
	if c.JSON {
		c.Emit(rep, "")
	} else if rep.OK {
		fmt.Fprintf(c.Out, "guard: clean (%s)%s\n", rep.Mode, suppressedNote(rep))
	} else {
		for _, f := range rep.Findings {
			where := f.Path
			if f.Ref != "" {
				where = strings.TrimSpace(f.Ref + " " + where)
			}
			fmt.Fprintf(c.Err, "guard: [%s] %s: %s%s\n", f.Kind, where, f.Detail, linesNote(f.Lines))
		}
		fmt.Fprintf(c.Err, "guard: blocked, %d finding(s)%s. Move the content into .incognito/ or remove it.\n", len(rep.Findings), suppressedNote(rep))
	}
	if !rep.OK {
		return quietExit{ExitUnsafe}
	}
	return nil
}

func splitZ(s string) []string {
	var out []string
	for _, p := range strings.Split(s, "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func gitq(root string, args ...string) (string, error) {
	return git.Run(root, append([]string{"-c", "core.quotepath=off"}, args...)...)
}

func scanStaged(root string, sc *guard.Scanner) ([]guard.Finding, error) {
	names, err := gitq(root, "diff", "--cached", "--name-only", "-z", "--no-renames", "--diff-filter=ACMRT")
	if err != nil {
		return nil, err
	}
	ctx, stop := fsx.SignalContext(context.Background())
	defer stop()
	files, err := guard.DiffFiles(ctx, root, "diff", "--cached", "-U0", "--no-color", "--no-ext-diff", "--no-renames", "--diff-filter=ACMRT")
	if err != nil {
		return nil, fmt.Errorf("diff scan failed, blocking: %w", err)
	}
	return append(sc.Paths(splitZ(names), ""), sc.Added(files, "")...), nil
}

func scanRange(root string, sc *guard.Scanner, rng string) ([]guard.Finding, error) {
	base, head, ok := strings.Cut(rng, "..")
	if !ok || head == "" || strings.HasPrefix(base, "-") || strings.HasPrefix(head, "-") {
		return nil, errors.New("--range wants <base>..<head>")
	}
	var revs string
	var err error
	if base == "" || base == zeroSHA {
		revs, err = gitq(root, "rev-list", "--reverse", head, "--not", "--remotes", "--")
	} else {
		revs, err = gitq(root, "rev-list", "--reverse", base+".."+head, "--")
	}
	if err != nil {
		return nil, err
	}
	var out []guard.Finding
	ctx, stop := fsx.SignalContext(context.Background())
	defer stop()
	for _, sha := range strings.Fields(revs) {
		ref := sha[:min(12, len(sha))]
		msg, err := gitq(root, "log", "-1", "--format=%B", sha, "--")
		if err != nil {
			return nil, err
		}
		names, err := gitq(root, "show", "-m", "--first-parent", "--format=", "--name-only", "-z", "--no-renames", "--diff-filter=ACMRT", sha, "--")
		if err != nil {
			return nil, err
		}
		files, err := guard.DiffFiles(ctx, root, "show", "-m", "--first-parent", "--format=", "-U0", "--no-color", "--no-ext-diff", "--no-renames", "--diff-filter=ACMRT", sha, "--")
		if err != nil {
			return nil, fmt.Errorf("diff scan failed at %s, blocking: %w", ref, err)
		}
		out = append(out, sc.Message(msg, ref)...)
		out = append(out, sc.Paths(splitZ(names), ref)...)
		out = append(out, sc.Added(files, ref)...)
	}
	return out, nil
}

func guardIndex(c *Ctx, args []string) error {
	fs := c.flags("guard index")
	keyed := fs.Bool("keyed", false, "force HMAC tags (the default unless GITINCOGNITO_GUARD_KEYED=0)")
	rekey := fs.Bool("rekey", false, "replace the project key, implies --keyed")
	if err := fs.Parse(args); err != nil {
		return err
	}
	info := project.Detect(c.Cwd)
	_, p, err := linkedProject(c, info)
	if err != nil {
		return err
	}
	if p == nil || !notesLinked(*p) {
		return fmt.Errorf("%s is not linked, run: git incognito link", info.Root)
	}
	useKey := *keyed || *rekey || envvar.Get(guard.EnvKeyed) != "0"
	ix, _, err := guard.Rebuild(guard.IndexPath(c.Home, p.Name), notesDirOf(*p), useKey, *rekey)
	if err != nil {
		return err
	}
	prm := guard.ParamsFromEnv()
	notes, skipped := guard.Coverage(notesDirOf(*p), prm)
	if skipped == nil {
		skipped = []string{}
	}
	human := fmt.Sprintf("indexed %d fingerprints from %d notes for %s (keyed: %t)", ix.Len(), notes, p.Name, ix.Keyed)
	if len(skipped) > 0 {
		human += fmt.Sprintf("\nwarning: %d note(s) have no fingerprints and are not guarded (shorter than the minimum chunk size of %d bytes). Lower %s to cover them:", len(skipped), prm.SkipBelow, guard.EnvSkipBelow)
		for _, n := range skipped {
			human += "\n  " + n
		}
	}
	c.Emit(map[string]any{"ok": true, "project": p.Name, "fingerprints": ix.Len(), "keyed": ix.Keyed, "notes": notes, "skipped": skipped}, human)
	return nil
}

func guardInstall(c *Ctx, args []string) error {
	fs := c.flags("guard install")
	bin := fs.String("bin", guardBin(), "binary path baked into the hooks")
	airlock := fs.Bool("airlock", false, "install the Claude Code airlock hook (project-local settings only)")
	dry := fs.Bool("print", false, "with --airlock: show the entry, write nothing")
	settings := fs.String("settings", "", "with --airlock: settings file (default .claude/settings.local.json in the repo)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return errors.New("guard install must run inside a git repository")
	}
	if *airlock {
		return installAirlock(c, info.Root, *bin, *settings, *dry)
	}
	env, err := project.InstallGuardReport(info.Root, *bin)
	if err != nil {
		return hooksPathError(err)
	}
	human := "installed pre-commit and pre-push guards"
	for _, w := range env.Warnings {
		human += "\nwarning: " + w
	}
	c.Emit(map[string]any{"ok": true, "hooks": []string{"pre-commit", "pre-push"}, "warnings": env.Warnings}, human)
	return nil
}

// hooksPathError turns the tracked-hooks-path refusal into exit 2 with the
// lines the user can paste into their own hook files.
func hooksPathError(err error) error {
	if !errors.Is(err, project.ErrTrackedHooksPath) {
		return err
	}
	return Unsafe("%v\nAdd this to your pre-commit hook: git-incognito guard check --staged\nAdd this to your pre-push hook: git incognito hooks snippet <lefthook|husky|pre-commit> prints the full range check", err)
}

// guardList edits guard.block or guard.words in the registry row.
func guardList(c *Ctx, key string, args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	info := project.Detect(c.Cwd)
	reg, p, err := linkedProject(c, info)
	if err != nil {
		return err
	}
	if p == nil {
		return fmt.Errorf("%s is not linked, run: git incognito link", info.Root)
	}
	list := &p.Guard.Block
	if key == "words" {
		list = &p.Guard.Words
	}
	switch args[0] {
	case "list":
	case "add":
		for _, v := range args[1:] {
			if v != "" && !slices.Contains(*list, v) {
				*list = append(*list, v)
			}
		}
	case "rm":
		*list = slices.DeleteFunc(*list, func(s string) bool { return slices.Contains(args[1:], s) })
	default:
		return fmt.Errorf("usage: git incognito guard %s <list|add|rm> [value...]", key)
	}
	if args[0] != "list" {
		if err := reg.Save(store.RegistryPath(c.Home)); err != nil {
			return err
		}
		if err := store.CommitRegistry(store.CentralDir(c.Home), "chore: guard "+key+" for "+p.Name); err != nil {
			return err
		}
	}
	c.Emit(map[string]any{"ok": true, key: *list}, strings.Join(*list, "\n"))
	return nil
}

// linesNote renders matched line ranges as " (lines 3-9, 14)".
func linesNote(rs []guard.LineRange) string {
	if len(rs) == 0 {
		return ""
	}
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = strconv.Itoa(r.Start)
		if r.End != r.Start {
			parts[i] += "-" + strconv.Itoa(r.End)
		}
	}
	return " (lines " + strings.Join(parts, ", ") + ")"
}

func suppressedNote(rep guard.Report) string {
	var parts []string
	if rep.Suppressed > 0 {
		parts = append(parts, strconv.Itoa(rep.Suppressed)+" baselined")
	}
	if len(rep.Allowed) > 0 {
		parts = append(parts, strconv.Itoa(len(rep.Allowed))+" inline allow")
	}
	if len(parts) == 0 {
		return ""
	}
	return ", " + strings.Join(parts, ", ")
}

// guardBaseline records today's findings as accepted, so only new ones block.
func guardBaseline(c *Ctx, args []string) error {
	fs := c.flags("guard baseline")
	rng := fs.String("range", "", "baseline the commits in <base>..<head> instead of the staged changes")
	wipe := fs.Bool("clear", false, "remove every baseline entry")
	list := fs.Bool("list", false, "print the entries")
	prune := fs.Bool("prune", false, "remove entries that no longer match")
	if err := fs.Parse(args); err != nil {
		return err
	}
	info := project.Detect(c.Cwd)
	_, p, err := linkedProject(c, info)
	if err != nil {
		return err
	}
	if p == nil {
		return fmt.Errorf("%s is not linked, run: git incognito link", info.Root)
	}
	path := guard.BaselinePath(c.Home, p.Name)
	bl, err := guard.LoadBaseline(path)
	if err != nil {
		return err
	}
	type out struct {
		Schema  int                   `json:"schema"`
		OK      bool                  `json:"ok"`
		Added   int                   `json:"added"`
		Removed int                   `json:"removed"`
		Total   int                   `json:"total"`
		Entries []guard.BaselineEntry `json:"entries,omitempty"`
	}
	switch {
	case *list:
		c.Emit(out{1, true, 0, 0, len(bl.Entries), bl.Entries}, fmt.Sprintf("baseline: %d entries", len(bl.Entries)))
		return nil
	case *wipe:
		if err := (guard.Baseline{Schema: guard.BaselineSchema, Entries: []guard.BaselineEntry{}}).Save(path); err != nil {
			return err
		}
		c.Emit(out{1, true, 0, 0, 0, nil}, "baseline: cleared")
		return nil
	}
	rep, err := buildGuardReportOpt(c, info, *rng, false)
	if err != nil {
		return err
	}
	if *prune {
		n := bl.Prune(rep.Findings)
		if n > 0 {
			if err := bl.Save(path); err != nil {
				return err
			}
		}
		c.Emit(out{1, true, 0, n, len(bl.Entries), nil}, fmt.Sprintf("baseline: %d removed, %d total", n, len(bl.Entries)))
		return nil
	}
	n := bl.Add(rep.Findings)
	if err := bl.Save(path); err != nil {
		return err
	}
	c.Emit(out{1, true, n, 0, len(bl.Entries), nil}, fmt.Sprintf("baseline: %d added, %d total", n, len(bl.Entries)))
	return nil
}

// writeSARIFFile writes the report as SARIF when a path is given. It runs
// before the verdict is printed, so a blocked run still leaves the file.
func writeSARIFFile(path string, rep guard.Report) error {
	if path == "" {
		return nil
	}
	var b bytes.Buffer
	if err := guard.WriteSARIF(&b, rep, currentVersion().Version); err != nil {
		return err
	}
	return fsx.WriteFileAtomic(path, b.Bytes(), 0o644)
}
