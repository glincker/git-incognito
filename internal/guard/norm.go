package guard

import (
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// NormVersion is the version of the text normalisation. It is stored in the
// index params, so a change of the pipeline rebuilds old indexes.
// 2: UTF-16 and BOM decoding, NFKC, bidi controls, dash and line separators.
const NormVersion = 2

// zeroWidth lists characters that render as nothing and are dropped.
func zeroWidth(r rune) bool {
	switch {
	case r == 0x00AD, r == 0x061C, r == 0x180E, r == 0x200B, r == 0x200C, r == 0x200D,
		r == 0x200E, r == 0x200F, r == 0x2060, r == 0xFEFF,
		r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069,
		r >= 0xFE00 && r <= 0xFE0F: // variation selectors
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
	case r == 0x2028 || r == 0x2029 || r == 0x0085 || r == '\r':
		return '\n'
	case r >= 0x2010 && r <= 0x2015 || r == 0x2212 || r == 0xFE58 || r == 0xFE63:
		return '-'
	case r == 0x2018 || r == 0x2019 || r == 0x201B:
		return '\''
	case r == 0x201C || r == 0x201D || r == 0x201F:
		return '"'
	}
	return r
}

// Combining marks count as word runes, so a mark with no precomposed form
// never splits a word.
func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// DecodeText returns data as UTF-8. A UTF-8 BOM is dropped. UTF-16 with a BOM
// (either byte order) is decoded. UTF-16 without a BOM is decoded only when the
// bytes look like mostly ASCII text in one byte order and decode without NULs.
// Anything else is returned unchanged.
func DecodeText(data []byte) []byte {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return data[3:]
	}
	if len(data) >= 2 {
		switch {
		case data[0] == 0xFF && data[1] == 0xFE:
			return decodeUTF16(data[2:], false)
		case data[0] == 0xFE && data[1] == 0xFF:
			return decodeUTF16(data[2:], true)
		}
	}
	if big, ok := sniffUTF16(data); ok {
		if out := decodeUTF16(data, big); bytesNoNUL(out) {
			return out
		}
	}
	return data
}

func bytesNoNUL(b []byte) bool {
	for _, c := range b {
		if c == 0 {
			return false
		}
	}
	return true
}

// sniffUTF16 guesses a BOM-less UTF-16 byte order from the first 512 bytes.
func sniffUTF16(data []byte) (bigEndian, ok bool) {
	n := min(len(data), 512) &^ 1
	if n < 4 {
		return false, false
	}
	even, odd := 0, 0
	for i := 0; i < n; i += 2 {
		if data[i] == 0 {
			even++
		}
		if data[i+1] == 0 {
			odd++
		}
	}
	units := n / 2
	switch {
	case odd*10 >= units*8 && even == 0:
		return false, true
	case even*10 >= units*8 && odd == 0:
		return true, true
	}
	return false, false
}

func decodeUTF16(b []byte, big bool) []byte {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if big {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return []byte(string(utf16.Decode(u)))
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// Normalize reduces text to lower case words separated by one space. Case,
// whitespace, line wrapping, comment markers, bullets, quotes and other
// punctuation do not survive, so a reshaped copy yields the same stream.
// A list number at the start of a line ("12." or "3)") is dropped too.
func Normalize(data []byte) []byte {
	out := normalizeOnce(DecodeText(data))
	// Lower casing can leave a sequence that NFKC would compose or reorder,
	// so non-ASCII text is run again until stable (two passes in practice).
	for i := 0; i < 4 && !isASCII(out); i++ {
		next := normalizeOnce(out)
		if string(next) == string(out) {
			break
		}
		out = next
	}
	return out
}

func normalizeOnce(data []byte) []byte {
	if !isASCII(data) {
		// NFKC composes decomposed accents and folds compatibility forms
		// (ligatures, superscripts, fullwidth) so both spellings agree.
		data = norm.NFKC.Bytes(data)
	}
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
