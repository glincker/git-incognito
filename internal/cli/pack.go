package cli

import (
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/glincker/git-incognito/internal/pack"
	"github.com/glincker/git-incognito/internal/project"
)

func init() { commands["pack"] = cmdPack }

const packUsage = "usage: git incognito pack \"<task>\" [--budget N] [--explain] [--format md|json] [--json]\n" +
	"       git incognito pack from-diff [--range base..head | --staged] [--budget N] [--explain] [--format md|json]\n" +
	"       git incognito pack eval --fixtures <dir> [--budget N]"

// parseMixed lets flags appear before or after the positional words.
func parseMixed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func cmdPack(c *Ctx, args []string) error {
	if len(args) == 0 {
		return errors.New(packUsage)
	}
	switch args[0] {
	case "eval":
		return packEval(c, args[1:])
	case "from-diff":
		return packRun(c, args[1:], true)
	}
	return packRun(c, args, false)
}

func packRun(c *Ctx, args []string, fromDiff bool) error {
	fs := c.flags("pack")
	budget := fs.Int("budget", 0, "token budget, default from GITINCOGNITO_PACK_BUDGET")
	explain := fs.Bool("explain", false, "show why each section was chosen or dropped")
	format := fs.String("format", "md", "md or json")
	var rng *string
	var staged *bool
	if fromDiff {
		rng = fs.String("range", "", "base..head commit range")
		staged = fs.Bool("staged", false, "use staged changes")
	}
	words, err := parseMixed(fs, args)
	if err != nil {
		return err
	}
	if *format != "md" && *format != "json" {
		return fmt.Errorf("unknown format %q, use md or json", *format)
	}
	cfg := pack.ConfigFromEnv(nil)
	info := project.Detect(c.Cwd)
	_, p, err := linkedProject(c, info)
	if err != nil {
		return err
	}
	if p == nil || !notesLinked(*p) {
		return fmt.Errorf("%s is not linked, run: git incognito link", info.Root)
	}
	var task string
	if fromDiff {
		if len(words) > 0 {
			return errors.New(packUsage)
		}
		if task, err = cfg.TaskFromDiff(info.Root, *rng, *staged); err != nil {
			return err
		}
	} else {
		if task = strings.TrimSpace(strings.Join(words, " ")); task == "" {
			return errors.New(packUsage)
		}
	}
	res, _, err := cfg.Build(notesDirOf(*p), task, *budget, *explain || c.JSON || *format == "json")
	if err != nil {
		return err
	}
	if c.JSON || *format == "json" {
		if !*explain {
			res.Dropped = nil
		}
		c.Emit(res, "")
		return nil
	}
	fmt.Fprint(c.Out, res.Markdown())
	if *explain {
		fmt.Fprint(c.Err, res.Explain(cfg.ExplainMax))
	}
	return nil
}

func packEval(c *Ctx, args []string) error {
	fs := c.flags("pack eval")
	dir := fs.String("fixtures", "", "folder with notes/ and queries.json")
	budget := fs.Int("budget", 0, "token budget per query")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" {
		return errors.New(packUsage)
	}
	cfg := pack.ConfigFromEnv(nil)
	rep, err := cfg.Eval(*dir, *budget)
	if err != nil {
		return err
	}
	if c.JSON {
		c.Emit(rep, "")
		return nil
	}
	fmt.Fprintf(c.Out, "queries %d, budget %d tokens, k %d\n", rep.Queries, rep.Budget, rep.K)
	for _, r := range rep.Rows {
		fmt.Fprintf(c.Out, "  recall@k %.2f  pack %.2f  %5d tokens  %s\n", r.RecallAtK, r.PackRecall, r.Tokens, r.Task)
	}
	fmt.Fprintf(c.Out, "mean recall@%d %.3f, mean pack recall %.3f, mean tokens %.0f of %d in all notes (%.0f%% fewer)\n",
		rep.K, rep.MeanRecallAtK, rep.MeanPackRecall, rep.MeanTokens, rep.AllNotesTokens, rep.TokenReduction*100)
	return nil
}
