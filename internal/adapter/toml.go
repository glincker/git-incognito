package adapter

import (
	"fmt"
	"strconv"
	"strings"
)

// table holds one TOML table: values by key and the line each key was set on.
type table struct {
	vals  map[string]any
	lines map[string]int
	start int
}

func newTable() *table { return &table{vals: map[string]any{}, lines: map[string]int{}} }

type document struct {
	top     *table
	targets []*table
}

// parseTOML reads the small subset adapters need: top level keys, [[target]]
// tables, strings, integers and one-line string arrays.
func parseTOML(file string, data []byte) (*document, error) {
	doc := &document{top: newTable()}
	cur := doc.top
	for i, raw := range strings.Split(string(data), "\n") {
		n := i + 1
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if line != "[[target]]" {
				return nil, fmt.Errorf("%s:%d: unsupported table %s, only [[target]] is allowed", file, n, line)
			}
			cur = newTable()
			cur.start = n
			doc.targets = append(doc.targets, cur)
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			return nil, fmt.Errorf("%s:%d: expected key = value", file, n)
		}
		key := strings.TrimSpace(line[:eq])
		if key == "" || strings.ContainsAny(key, " \t\"'.") {
			return nil, fmt.Errorf("%s:%d: invalid key %q", file, n, key)
		}
		if _, dup := cur.vals[key]; dup {
			return nil, fmt.Errorf("%s:%d: duplicate key %q", file, n, key)
		}
		v, err := parseValue(strings.TrimSpace(line[eq+1:]))
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %s: %v", file, n, key, err)
		}
		cur.vals[key] = v
		cur.lines[key] = n
	}
	return doc, nil
}

func parseValue(s string) (any, error) {
	switch {
	case s == "":
		return nil, fmt.Errorf("missing value")
	case s[0] == '"':
		v, rest, err := parseString(s)
		if err != nil {
			return nil, err
		}
		if r := strings.TrimSpace(rest); r != "" && !strings.HasPrefix(r, "#") {
			return nil, fmt.Errorf("unexpected text after string: %q", r)
		}
		return v, nil
	case s[0] == '[':
		return parseArray(s)
	default:
		if i := strings.Index(s, "#"); i >= 0 {
			s = strings.TrimSpace(s[:i])
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return nil, fmt.Errorf("unsupported value %q, use a quoted string or an integer", s)
		}
		return n, nil
	}
}

// parseString reads a basic string at the start of s and returns the rest.
func parseString(s string) (string, string, error) {
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch c := s[i]; c {
		case '"':
			return b.String(), s[i+1:], nil
		case '\\':
			i++
			if i >= len(s) {
				return "", "", fmt.Errorf("unterminated escape")
			}
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			default:
				return "", "", fmt.Errorf("unsupported escape \\%c", s[i])
			}
		default:
			b.WriteByte(c)
		}
	}
	return "", "", fmt.Errorf("unterminated string")
}

func parseArray(s string) (any, error) {
	rest := strings.TrimSpace(s[1:])
	out := []string{}
	for {
		if strings.HasPrefix(rest, "]") {
			if r := strings.TrimSpace(rest[1:]); r != "" && !strings.HasPrefix(r, "#") {
				return nil, fmt.Errorf("unexpected text after array: %q", r)
			}
			return out, nil
		}
		if !strings.HasPrefix(rest, `"`) {
			return nil, fmt.Errorf("arrays hold quoted strings on one line")
		}
		v, r, err := parseString(rest)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		rest = strings.TrimSpace(r)
		rest = strings.TrimSpace(strings.TrimPrefix(rest, ","))
		if rest == "" {
			return nil, fmt.Errorf("unterminated array")
		}
	}
}
