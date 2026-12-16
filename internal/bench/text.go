package bench

import (
	"math/rand/v2"
	"strconv"
	"strings"
)

var (
	onsets = []string{"b", "br", "c", "d", "dr", "f", "g", "gl", "k", "l", "m", "n", "p", "pl", "r", "s", "st", "t", "tr", "v", "z"}
	vowels = []string{"a", "e", "i", "o", "u", "ai", "ou", "ea"}
	codas  = []string{"", "", "n", "r", "s", "t", "l", "m", "x", "nd"}
)

const vocabSize = 600

var proseFrames = []string{
	"We agreed that {n} should {v} the {n} before the {n} review on day {N}.",
	"The {n} for {n} stays open until {n} signs off, so do not {v} it early.",
	"Next step: {v} every {n} that touches {n}, then ask {n} about the {n} budget.",
	"If the {n} drifts past {N} percent, {v} the {n} and note why in the {n} log.",
	"Reminder to self: the {n} and the {n} are owned by {n}, not by us.",
	"Open question about {n}: should we {v} it now or wait for the {n} cycle?",
	"Draft plan: {v} the {n}, measure the {n}, and compare against the {n} baseline of {N}.",
}

var codeFrames = []string{
	"func {i}(ctx context.Context, {n} string) error {",
	"\tif {n}.{i} > {N} {",
	"\t\treturn fmt.Errorf(\"{n} {n} failed: %w\", err)",
	"\t}",
	"const {I}Limit = {N}",
	"\t{n} := cache.Get(\"{n}-{n}-{N}\")",
	"\tlog.Printf(\"{v} {n} step {N}\")",
	"type {I} struct{ {I}Name string }",
	"\tfor _, {n} := range {i}List {",
	"\t{n}.{i}({N}, \"{n}\")",
}

// gen draws all text from one random stream and one shared vocabulary, so
// notes and clean diffs overlap in words but never in whole passages.
type gen struct {
	r     *rand.Rand
	vocab []string
	set   map[string]bool
}

func newGen(r *rand.Rand) *gen {
	g := &gen{r: r, set: map[string]bool{}}
	for len(g.vocab) < vocabSize {
		var b strings.Builder
		for i, n := 0, 2+r.IntN(2); i < n; i++ {
			b.WriteString(onsets[r.IntN(len(onsets))])
			b.WriteString(vowels[r.IntN(len(vowels))])
			b.WriteString(codas[r.IntN(len(codas))])
		}
		if w := b.String(); !g.set[w] {
			g.set[w] = true
			g.vocab = append(g.vocab, w)
		}
	}
	return g
}

// with returns a generator sharing the vocabulary but using another stream.
func (g *gen) with(r *rand.Rand) *gen { return &gen{r: r, vocab: g.vocab, set: g.set} }

func (g *gen) word() string { return g.vocab[g.r.IntN(len(g.vocab))] }

func title(w string) string { return strings.ToUpper(w[:1]) + w[1:] }

func (g *gen) fill(frame string) string {
	var b strings.Builder
	for i := 0; i < len(frame); i++ {
		if frame[i] != '{' || i+2 >= len(frame) || frame[i+2] != '}' {
			b.WriteByte(frame[i])
			continue
		}
		switch frame[i+1] {
		case 'n':
			b.WriteString(g.word())
		case 'v':
			b.WriteString(g.word())
		case 'N':
			b.WriteString(strconv.Itoa(2 + g.r.IntN(990)))
		case 'i':
			b.WriteString(g.word() + title(g.word()))
		case 'I':
			b.WriteString(title(g.word()) + title(g.word()))
		default:
			b.WriteByte(frame[i])
			continue
		}
		i += 2
	}
	return b.String()
}

func wrap(text string, width int) string {
	var lines []string
	cur := ""
	for _, w := range strings.Fields(text) {
		if cur != "" && len(cur)+1+len(w) > width {
			lines = append(lines, cur)
			cur = w
			continue
		}
		if cur != "" {
			cur += " "
		}
		cur += w
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return strings.Join(lines, "\n")
}

const proseWidth = 76

func (g *gen) paragraph() string {
	var s []string
	for i, n := 0, 3+g.r.IntN(3); i < n; i++ {
		s = append(s, g.fill(proseFrames[g.r.IntN(len(proseFrames))]))
	}
	return wrap(strings.Join(s, " "), proseWidth)
}

func (g *gen) codeBlock() string {
	lines := []string{"```go"}
	for i, n := 0, 5+g.r.IntN(5); i < n; i++ {
		lines = append(lines, g.fill(codeFrames[g.r.IntN(len(codeFrames))]))
	}
	return strings.Join(append(lines, "```"), "\n")
}

func (g *gen) bullets() string {
	var lines []string
	for i, n := 0, 3+g.r.IntN(3); i < n; i++ {
		lines = append(lines, "- "+g.fill(proseFrames[g.r.IntN(len(proseFrames))]))
	}
	return strings.Join(lines, "\n")
}

// section returns one block of text. codeBias is the percent chance of code.
func (g *gen) section(codeBias int) string {
	x := g.r.IntN(100)
	switch {
	case x < codeBias:
		return g.codeBlock()
	case x < codeBias+(100-codeBias)/4:
		return g.bullets()
	}
	return g.paragraph()
}

// boilerplate is a pool of passages that several notes and clean diffs share.
// Passages used by more than one note are dropped from the index; the ones
// used by a single note stay in it and act as hard negatives.
func (g *gen) boilerplate(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = g.paragraph() + "\n\n" + g.paragraph()
	}
	return out
}

const boilerNotePct = 40

func (g *gen) note(target int, boiler []string) string {
	var b strings.Builder
	b.WriteString("# " + title(g.word()) + " " + g.word() + "\n\n")
	for b.Len() < target {
		b.WriteString("## " + title(g.word()) + " " + g.word() + "\n\n")
		b.WriteString(g.section(25) + "\n\n")
		b.WriteString(g.section(25) + "\n\n")
	}
	if g.r.IntN(100) < boilerNotePct {
		b.WriteString(boiler[g.r.IntN(len(boiler))] + "\n")
	}
	return b.String()
}

func (g *gen) cleanFile(target int, boiler []string, withBoiler bool) string {
	var parts []string
	n := 0
	for n < target {
		s := g.section(60)
		parts = append(parts, s)
		n += len(s) + 2
	}
	if withBoiler {
		parts = append(parts, boiler[g.r.IntN(len(boiler))])
	}
	return strings.Join(parts, "\n\n") + "\n"
}
