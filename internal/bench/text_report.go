package bench

import (
	"fmt"
	"io"
	"text/tabwriter"
)

func pct(x float64) string { return fmt.Sprintf("%.1f%%", x*100) }

// WriteText prints the report as aligned tables.
func (r *Report) WriteText(w io.Writer) {
	fmt.Fprintf(w, "guard benchmark: seed %d, %d notes, %d cases per transform, %d clean and %d hard negative diffs\n",
		r.Config.Seed, r.Config.Notes, r.Config.Cases, r.Config.Clean, r.Config.Hard)
	fmt.Fprintf(w, "chunk avg %d, min matches %d, min percent %d, %d index chunks\n\n",
		r.Params.Avg, r.MinMatches, r.MinPercent, r.IndexChunks)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "transform\trecall\t95% interval\thits")
	for _, t := range r.Transforms {
		fmt.Fprintf(tw, "%s\t%s\t%s to %s\t%d/%d\n", t.Name, pct(t.Rate.Rate), pct(t.Lo), pct(t.Hi), t.Hits, t.N)
	}
	tw.Flush()
	fmt.Fprintf(w, "\nfalse positives, clean diffs: %d of %d, %.2f per 1000 (95%% interval %.2f to %.2f)\n",
		r.Clean.Hits, r.Clean.N, r.Clean.Per1000, r.Clean.Lo1000, r.Clean.Hi1000)
	fmt.Fprintf(w, "false positives, hard negatives: %d of %d, %.2f per 1000 (95%% interval %.2f to %.2f)\n",
		r.Hard.Hits, r.Hard.N, r.Hard.Per1000, r.Hard.Lo1000, r.Hard.Hi1000)
	if l := r.Latency; l != nil {
		fmt.Fprintf(w, "scan latency per diff: median %d us, p95 %d us; index build %d ms\n", l.MedianUS, l.P95US, l.IndexBuildMS)
	}
	if len(r.Sweep) > 0 {
		fmt.Fprintln(w, "\nsweep (mean recall is the unweighted mean over transforms; * marks the current setting)")
		tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "\tchunk avg\tmin matches\tmin percent\tmean recall\tFP per 1000\thard per 1000\tindex chunks")
		for _, s := range r.Sweep {
			mark := ""
			if s.Default {
				mark = "*"
			}
			fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%s\t%.2f\t%.2f\t%d\n", mark, s.Avg, s.MinMatches, s.MinPercent, pct(s.MeanRecall), s.FPPer1000, s.HardPer1000, s.IndexChunks)
		}
		tw.Flush()
	}
}
