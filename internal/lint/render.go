package lint

import (
	"fmt"
	"io"
)

// WriteText prints one block per finding.
func WriteText(w io.Writer, r Report) {
	if len(r.Findings) == 0 {
		fmt.Fprintf(w, "lint: clean (%d files)\n", r.FilesScanned)
		return
	}
	for _, f := range r.Findings {
		fmt.Fprintf(w, "%s:%d:%d %s [%s] %s\n", f.Path, f.Line, f.Column, f.Severity, f.ID, f.Message)
		if f.Excerpt != "" {
			fmt.Fprintf(w, "  > %s\n", f.Excerpt)
		}
		for _, l := range f.Related {
			fmt.Fprintf(w, "  see %s:%d\n", l.Path, l.Line)
		}
		fmt.Fprintf(w, "  fix: %s\n", f.Fix)
	}
	fmt.Fprintf(w, "lint: %d findings in %d files\n", len(r.Findings), r.FilesScanned)
}
