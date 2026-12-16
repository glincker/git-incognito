package guard

import (
	"unicode"
	"unicode/utf8"
)

// NormVersion is the version of the text normalisation. It is stored in the
// index params, so a change of the pipeline rebuilds old indexes.
const NormVersion = 1

// zeroWidth lists characters that render as nothing and are dropped.
func zeroWidth(r rune) bool {
	switch r {
	case 0x00AD, 0x200B, 0x200C, 0x200D, 0x2060, 0xFEFF:
		return true
	}
	return false
}

// fold maps look-alike characters to one form without any dependency: fullwidth
// ASCII, no-break and typographic spaces, and curly quotes or dashes.
func fold(r rune) rune {
	switch {
	case r >= 0xFF01 && r <= 0xFF5E:
		return r - 0xFEE0
	case r == 0x3000 || r == 0x00A0 || (r >= 0x2000 && r <= 0x200A) || r == 0x202F || r == 0x205F:
		return ' '
	case r == 0x2018 || r == 0x2019 || r == 0x201B:
		return '\''
	case r == 0x201C || r == 0x201D || r == 0x201F:
		return '"'
	}
	return r
}

func isWordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// Normalize reduces text to lower case words separated by one space. Case,
// whitespace, line wrapping, comment markers, bullets, quotes and other
// punctuation do not survive, so a reshaped copy yields the same stream.
// A list number at the start of a line ("12." or "3)") is dropped too.
func Normalize(data []byte) []byte {
	out := make([]byte, 0, len(data))
	var word []byte
	atLineStart, digitsOnly := true, true
	emit := func(endRune rune) {
		if len(word) == 0 {
			return
		}
		listNo := atLineStart && digitsOnly && (endRune == '.' || endRune == ')')
		if !listNo {
			if len(out) > 0 {
				out = append(out, ' ')
			}
			out = append(out, word...)
		}
		word, atLineStart = word[:0], false
	}
	for i := 0; i < len(data); {
		r, n := utf8.DecodeRune(data[i:])
		i += n
		if zeroWidth(r) {
			continue
		}
		r = fold(r)
		switch {
		case isWordRune(r):
			if len(word) == 0 {
				digitsOnly = true
			}
			digitsOnly = digitsOnly && unicode.IsDigit(r)
			word = utf8.AppendRune(word, unicode.ToLower(r))
		case r == '\n':
			emit(r)
			atLineStart = true
		default:
			// Markers and bullets leave atLineStart set, so a list number
			// after them is still recognised.
			emit(r)
		}
	}
	emit('\n')
	return out
}
