package pack

import (
	"strings"
	"unicode"
)

var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields("the and for are but not you all can had her was one our out has have this that with from they will what when where which who how why into than then them these those been being does did its also use used using about over under any some such per via") {
		stop[w] = true
	}
}

func stem(w string) string {
	switch {
	case len(w) > 4 && strings.HasSuffix(w, "ies"):
		return w[:len(w)-3] + "y"
	case len(w) > 5 && strings.HasSuffix(w, "ing"):
		return w[:len(w)-3]
	case len(w) > 4 && strings.HasSuffix(w, "ed"):
		return w[:len(w)-2]
	case len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss"):
		return w[:len(w)-1]
	}
	return w
}

// Terms lowercases, splits on non alphanumerics and camelCase, drops stop words and stems.
func Terms(s string) []string {
	var out []string
	var b strings.Builder
	var prev rune
	emit := func() {
		if b.Len() >= 2 {
			if w := b.String(); !stop[w] {
				out = append(out, stem(w))
			}
		}
		b.Reset()
	}
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if unicode.IsUpper(r) && unicode.IsLower(prev) {
				emit()
			}
			b.WriteRune(unicode.ToLower(r))
		default:
			emit()
		}
		prev = r
	}
	emit()
	return out
}

func uniq(ts []string) []string {
	seen := make(map[string]bool, len(ts))
	out := ts[:0:0]
	for _, t := range ts {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}
