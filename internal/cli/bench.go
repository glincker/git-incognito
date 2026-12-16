package cli

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/glincker/git-incognito/internal/bench"
	"github.com/glincker/git-incognito/internal/guard"
)

func init() { commands["bench"] = cmdBench }

func cmdBench(c *Ctx, args []string) error {
	if len(args) == 0 || args[0] != "guard" {
		return errors.New("usage: git incognito bench guard [--seed N] [--sweep] [--out file] [--check-baseline file] [--write-baseline file] [--json]")
	}
	return benchGuard(c, args[1:])
}

// checkResult is the JSON shape of a baseline gate run.
type checkResult struct {
	OK          bool          `json:"ok"`
	Regressions []string      `json:"regressions"`
	Report      *bench.Report `json:"report"`
}

func benchGuard(c *Ctx, args []string) error {
	fs := c.flags("bench guard")
	seed := fs.Uint64("seed", 1, "seed of the synthetic corpus")
	sweep := fs.Bool("sweep", false, "also vary chunk average, min matches and min percent")
	out := fs.String("out", "", "write the JSON report to this file")
	check := fs.String("check-baseline", "", "fail with exit 2 when results are worse than this baseline file")
	write := fs.String("write-baseline", "", "write a baseline file from this run")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := bench.ConfigFromEnv(*seed)
	var base *bench.Report
	if *check != "" {
		var err error
		if base, err = bench.ReadBaseline(*check); err != nil {
			return err
		}
		cfg = base.Config
	}
	rep, err := bench.Run(bench.Options{
		Config: cfg, Params: guard.ParamsFromEnv(), Th: guard.ThresholdsFromEnv(),
		Sweep: *sweep, Timing: base == nil,
	})
	if err != nil {
		return err
	}
	if *out != "" {
		if err := rep.WriteJSON(*out); err != nil {
			return err
		}
	}
	if *write != "" {
		if err := rep.ForBaseline().WriteJSON(*write); err != nil {
			return err
		}
	}
	if base == nil {
		if c.JSON {
			return json.NewEncoder(c.Out).Encode(rep)
		}
		rep.WriteText(c.Out)
		return nil
	}
	regs := bench.Compare(base, rep, bench.TolerancesFromEnv())
	if regs == nil {
		regs = []string{}
	}
	if c.JSON {
		_ = json.NewEncoder(c.Out).Encode(checkResult{len(regs) == 0, regs, rep})
	} else if len(regs) == 0 {
		fmt.Fprintf(c.Out, "bench: within tolerance of %s\n", *check)
	} else {
		for _, r := range regs {
			fmt.Fprintln(c.Err, "bench: regression:", r)
		}
	}
	if len(regs) > 0 {
		return quietExit{ExitUnsafe}
	}
	return nil
}
