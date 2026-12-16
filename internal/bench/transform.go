package bench

import (
	"math/rand/v2"
	"slices"
	"strings"
)

// tctx carries what a transform may draw on. Clean makes unrelated filler.
type tctx struct {
	R          *rand.Rand
	G          *gen
	EditPct    int
	ReorderPct int
}

// Transform turns a private passage into the text a leak would carry.
type Transform struct {
	Name  string
	Doc   string
	Apply func(c *tctx, s string) string
}

// Transforms lists every simulated leak, in report order.
var Transforms = []Transform{
	{"verbatim", "unchanged copy", func(c *tctx, s string) string { return s }},
	{"crlf", "Windows line endings", func(c *tctx, s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }},
	{"rename_edit", "two identifiers renamed everywhere, a few percent of words replaced", renameEdit},
	{"reflow", "prose paragraphs rewrapped to a narrower width", reflow},
	{"whitespace", "tabs to spaces, double space after full stops", whitespace},
	{"reorder", "some neighbouring line pairs swapped", reorder},
	{"excerpt_25", "contiguous quarter of the passage", func(c *tctx, s string) string { return excerpt(c, s, 25) }},
	{"excerpt_50", "contiguous half of the passage", func(c *tctx, s string) string { return excerpt(c, s, 50) }},
	{"excerpt_75", "contiguous three quarters of the passage", func(c *tctx, s string) string { return excerpt(c, s, 75) }},
	{"case_lower", "everything lower case", func(c *tctx, s string) string { return strings.ToLower(s) }},
	{"comment_wrap", "every line prefixed as a comment", commentWrap},
	{"mixed", "private paragraphs alternating with unrelated paragraphs", mixed},
}

func lines(s string) []string { return strings.Split(strings.TrimRight(s, "\n"), "\n") }

func unlines(l []string) string { return strings.Join(l, "\n") + "\n" }

func isLetters(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

func splitPunct(tok string) (core, tail string) {
	i := len(tok)
	for i > 0 && strings.ContainsRune(".,:;)?", rune(tok[i-1])) {
		i--
	}
	return tok[:i], tok[i:]
}

func renameEdit(c *tctx, s string) string {
	var present []string
	seen := map[string]bool{}
	for _, tok := range strings.Fields(s) {
		core, _ := splitPunct(tok)
		if c.G.set[core] && !seen[core] {
			seen[core] = true
			present = append(present, core)
		}
	}
	rename := map[string]string{}
	for i := 0; i < 2 && len(present) > 0; i++ {
		k := c.R.IntN(len(present))
		rename[present[k]] = c.G.word()
		present = slices.Delete(present, k, k+1)
	}
	ls := lines(s)
	for i, l := range ls {
		toks := strings.Split(l, " ")
		for j, tok := range toks {
			core, tail := splitPunct(tok)
			if !isLetters(core) || !c.G.set[core] {
				continue
			}
			if to, ok := rename[core]; ok {
				toks[j] = to + tail
			} else if c.R.IntN(100) < c.EditPct {
				toks[j] = c.G.word() + tail
			}
		}
		ls[i] = strings.Join(toks, " ")
	}
	return unlines(ls)
}

const reflowWidth = 56

func reflow(c *tctx, s string) string {
	paras := strings.Split(strings.TrimRight(s, "\n"), "\n\n")
	for i, p := range paras {
		prose := true
		for _, l := range strings.Split(p, "\n") {
			if l == "" || strings.ContainsAny(l[:1], "#\t` -") {
				prose = false
			}
		}
		if prose {
			paras[i] = wrap(p, reflowWidth)
		}
	}
	return strings.Join(paras, "\n\n") + "\n"
}

func whitespace(c *tctx, s string) string {
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.ReplaceAll(s, ". ", ".  ")
}

func reorder(c *tctx, s string) string {
	ls := lines(s)
	for i := 0; i+1 < len(ls); i++ {
		if c.R.IntN(100) < c.ReorderPct {
			ls[i], ls[i+1] = ls[i+1], ls[i]
			i++
		}
	}
	return unlines(ls)
}

func excerpt(c *tctx, s string, pct int) string {
	ls := lines(s)
	want := len(s) * pct / 100
	start := c.R.IntN(len(ls))
	for start > 0 && lenFrom(ls, start) < want {
		start--
	}
	var out []string
	n := 0
	for _, l := range ls[start:] {
		if n >= want {
			break
		}
		out = append(out, l)
		n += len(l) + 1
	}
	return unlines(out)
}

func lenFrom(ls []string, from int) int {
	n := 0
	for _, l := range ls[from:] {
		n += len(l) + 1
	}
	return n
}

func commentWrap(c *tctx, s string) string {
	ls := lines(s)
	for i, l := range ls {
		ls[i] = "// " + l
	}
	return unlines(ls)
}

func mixed(c *tctx, s string) string {
	var out []string
	for _, p := range strings.Split(strings.TrimRight(s, "\n"), "\n\n") {
		out = append(out, p, c.G.paragraph())
	}
	return strings.Join(out, "\n\n") + "\n"
}
