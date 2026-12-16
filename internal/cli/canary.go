package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/canary"
	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/project"
)

func init() { commands["canary"] = cmdCanary }

// canaryStdin is a variable so tests can feed it.
var canaryStdin io.Reader = os.Stdin

const canaryUsage = "usage: git incognito canary plant|list|check|watch|remove ..."

func cmdCanary(c *Ctx, args []string) error {
	if len(args) == 0 {
		return errors.New(canaryUsage)
	}
	switch args[0] {
	case "plant":
		return canaryPlant(c, args[1:])
	case "list":
		return canaryList(c, args[1:])
	case "check":
		return canaryCheck(c, args[1:])
	case "watch":
		return canaryWatch(c, args[1:])
	case "remove":
		return canaryRemove(c, args[1:])
	}
	return errors.New(canaryUsage)
}

// CanaryFind lets other code (the leak guard) look for planted tokens in text.
func CanaryFind(home, source string, text []byte) ([]canary.Hit, error) {
	return canary.Find(home, source, text)
}

func canaryPlant(c *Ctx, args []string) error {
	fs := c.flags("canary plant")
	file := fs.String("file", "", "note to mark (default: every markdown note)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	info := project.Detect(c.Cwd)
	notes := filepath.Join(info.Root, ".incognito")
	if _, err := os.Stat(notes); err != nil {
		return fmt.Errorf("no notes folder at %s, run: git incognito link", notes)
	}
	tracked := func(abs string) bool {
		if !info.IsGit {
			return false
		}
		_, err := git.Run(info.Root, "ls-files", "--error-unmatch", "--", abs)
		return err == nil
	}
	files := []string{*file}
	if *file == "" {
		files = markdownNotes(notes)
		if len(files) == 0 {
			return errors.New("no markdown notes found, use --file")
		}
	} else if !filepath.IsAbs(*file) {
		// A relative --file is taken from the working directory, like any CLI path.
		files[0] = filepath.Join(c.Cwd, *file)
	}
	var planted []canary.Entry
	var lines []string
	for _, f := range files {
		e, fresh, err := canary.Plant(c.Home, info.Root, notes, f, tracked)
		if err != nil {
			return err
		}
		planted = append(planted, e)
		state := "kept"
		if fresh {
			state = "planted"
		}
		lines = append(lines, fmt.Sprintf("%s %s", state, e.File))
	}
	c.Emit(map[string]any{"schema": canary.SchemaVersion, "ok": true, "canaries": planted}, strings.Join(lines, "\n"))
	return nil
}

func markdownNotes(notes string) []string {
	var out []string
	_ = filepath.WalkDir(notes, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() && strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			out = append(out, p)
		}
		return nil
	})
	return out
}

func canaryList(c *Ctx, args []string) error {
	if err := c.flags("canary list").Parse(args); err != nil {
		return err
	}
	es, err := canary.List(c.Home)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, e := range es {
		fmt.Fprintf(&b, "%s  %s  %s\n", e.Token, e.Planted.Format("2006-01-02"), e.File)
	}
	c.Emit(map[string]any{"schema": canary.SchemaVersion, "ok": true, "canaries": es}, strings.TrimRight(b.String(), "\n"))
	return nil
}

func canaryRemove(c *Ctx, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: git incognito canary remove <token>")
	}
	if err := canary.Remove(c.Home, args[0]); err != nil {
		return err
	}
	c.Emit(map[string]any{"schema": canary.SchemaVersion, "ok": true}, "removed")
	return nil
}

func canaryCheck(c *Ctx, args []string) error {
	fs := c.flags("canary check")
	stdin := fs.Bool("stdin", false, "read text from stdin")
	staged := fs.Bool("staged", false, "scan the staged diff")
	rng := fs.String("range", "", "scan commits in <base>..<head>")
	if err := fs.Parse(args); err != nil {
		return err
	}
	paths := fs.Args()
	modes := 0
	for _, on := range []bool{*stdin, *staged, *rng != "", len(paths) > 0} {
		if on {
			modes++
		}
	}
	if modes != 1 {
		return errors.New("choose one of --stdin, --staged, --range or paths")
	}
	var hits []canary.Hit
	var err error
	mode := "paths"
	switch {
	case *stdin:
		mode = "stdin"
		var b []byte
		if b, err = io.ReadAll(canaryStdin); err == nil {
			hits, err = canary.Find(c.Home, "stdin", b)
		}
	case *staged:
		mode = "staged"
		hits, err = canaryGit(c, "staged", "diff", "--cached", "-U0", "--no-color", "--no-ext-diff", "--no-renames")
	case *rng != "":
		mode = "range"
		if base, head, ok := strings.Cut(*rng, ".."); !ok || head == "" || strings.HasPrefix(base, "-") || strings.HasPrefix(head, "-") {
			return errors.New("--range wants <base>..<head>")
		}
		hits, err = canaryGit(c, *rng, "log", "-p", "--format=%B", "-U0", "--no-color", "--no-ext-diff", *rng, "--")
	default:
		hits, err = canaryPaths(c, paths)
	}
	if err != nil {
		return err
	}
	if hits == nil {
		hits = []canary.Hit{}
	}
	rep := map[string]any{"schema": canary.SchemaVersion, "ok": len(hits) == 0, "mode": mode, "hits": hits}
	if c.JSON {
		c.Emit(rep, "")
	} else if len(hits) == 0 {
		fmt.Fprintf(c.Out, "canary: clean (%s)\n", mode)
	} else {
		for _, h := range hits {
			fmt.Fprintf(c.Err, "canary: %s found in %s (planted in %s)\n", h.Token, h.Source, h.File)
		}
	}
	if len(hits) > 0 {
		return quietExit{ExitUnsafe}
	}
	return nil
}

func canaryGit(c *Ctx, source string, args ...string) ([]canary.Hit, error) {
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return nil, errors.New("canary check must run inside a git repository")
	}
	out, err := gitq(info.Root, args...)
	if err != nil {
		return nil, err
	}
	return canary.Find(c.Home, source, []byte(out))
}

func canaryPaths(c *Ctx, paths []string) ([]canary.Hit, error) {
	max := canary.LimitsFromEnv().MaxBytes
	var hits []canary.Hit
	scan := func(p string) error {
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, max))
		if err != nil {
			return err
		}
		h, err := canary.Find(c.Home, p, b)
		hits = append(hits, h...)
		return err
	}
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			p = filepath.Join(c.Cwd, p)
		}
		fi, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() {
			if err := scan(p); err != nil {
				return nil, err
			}
			continue
		}
		err = filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == ".git" {
				return filepath.SkipDir
			}
			if d.Type().IsRegular() {
				return scan(q)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return hits, nil
}

type urlFlag []string

func (u *urlFlag) String() string     { return strings.Join(*u, ",") }
func (u *urlFlag) Set(v string) error { *u = append(*u, v); return nil }

func canaryWatch(c *Ctx, args []string) error {
	fs := c.flags("canary watch")
	var urls urlFlag
	fs.Var(&urls, "url", "public https page or raw url to fetch (repeatable)")
	_ = fs.Bool("once", true, "check once and exit (the only mode today)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(urls) == 0 {
		return errors.New("canary watch needs at least one --url")
	}
	l := canary.LimitsFromEnv()
	res, err := canary.Watch(c.Home, canary.NewClient(l), l, urls)
	if err != nil {
		return err
	}
	found, failed := 0, 0
	var b strings.Builder
	for _, r := range res {
		found += len(r.Hits)
		if r.Err != "" {
			failed++
			fmt.Fprintf(&b, "canary: %s: %s\n", r.URL, r.Err)
		}
		for _, h := range r.Hits {
			fmt.Fprintf(&b, "canary: %s found at %s (planted in %s)\n", h.Token, r.URL, h.File)
		}
	}
	rep := map[string]any{"schema": canary.SchemaVersion, "ok": found == 0 && failed == 0, "results": res}
	if c.JSON {
		c.Emit(rep, "")
	} else if b.Len() == 0 {
		fmt.Fprintf(c.Out, "canary: no tokens found at %d url(s)\n", len(res))
	} else {
		fmt.Fprint(c.Err, b.String())
	}
	if found > 0 {
		return quietExit{ExitUnsafe}
	}
	if failed > 0 {
		return fmt.Errorf("%d url(s) could not be fetched", failed)
	}
	return nil
}
