package policy

import (
	"fmt"
	"strconv"
	"strings"
)

// Kind is the value type a key holds.
type Kind int

const (
	KString Kind = iota
	KInt
	KBool
	KList
)

func (k Kind) String() string {
	return [...]string{"string", "integer", "boolean", "list of strings"}[k]
}

// Value is one parsed TOML value with the line it was set on.
type Value struct {
	Kind Kind
	Str  string
	Int  int
	Bool bool
	List []string
	Line int
}

// Render shows the value the way it is written in a policy file.
func (v Value) Render() string {
	switch v.Kind {
	case KString:
		return strconv.Quote(v.Str)
	case KInt:
		return strconv.Itoa(v.Int)
	case KBool:
		return strconv.FormatBool(v.Bool)
	}
	q := make([]string, len(v.List))
	for i, s := range v.List {
		q[i] = strconv.Quote(s)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// parsed maps a dotted key ("guard.min_matches") to its value.
type parsed map[string]Value

// parseTOML reads the subset policies need: [a.b] tables, strings, integers,
// booleans and one-line string arrays. It keeps going after an error so lint
// can report every problem in one run.
func parseTOML(data []byte) (parsed, []Issue) {
	out := parsed{}
	var issues []Issue
	prefix := ""
	for i, raw := range strings.Split(string(data), "\n") {
		n := i + 1
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		bad := func(format string, a ...any) {
			issues = append(issues, Issue{Severity: Error, Line: n, Msg: fmt.Sprintf(format, a...)})
		}
		if strings.HasPrefix(line, "[") {
			name, ok := tableName(line)
			if !ok {
				bad("malformed table header %s, use [name] or [name.sub]", line)
				prefix = "\x00bad"
				continue
			}
			prefix = name + "."
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			bad("expected key = value")
			continue
		}
		key := strings.TrimSpace(line[:eq])
		if !validKey(key) {
			bad("invalid key %q", key)
			continue
		}
		if prefix == "\x00bad" {
			continue
		}
		full := prefix + key
		if _, dup := out[full]; dup {
			bad("duplicate key %q", full)
			continue
		}
		v, err := parseValue(strings.TrimSpace(line[eq+1:]))
		if err != nil {
			bad("%s: %v", full, err)
			continue
		}
		v.Line = n
		out[full] = v
	}
	return out, issues
}

func tableName(line string) (string, bool) {
	if strings.HasPrefix(line, "[[") || !strings.HasSuffix(strings.SplitN(line, "#", 2)[0], "]") {
		return "", false
	}
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(strings.SplitN(line, "#", 2)[0]), "]")[1:])
	for _, part := range strings.Split(name, ".") {
		if !validKey(part) {
			return "", false
		}
	}
	return name, true
}

func validKey(k string) bool {
	if k == "" {
		return false
	}
	for _, r := range k {
		ok := r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}

func parseValue(s string) (Value, error) {
	switch {
	case s == "":
		return Value{}, fmt.Errorf("missing value")
	case s[0] == '"':
		v, rest, err := parseString(s)
		if err != nil {
			return Value{}, err
		}
		if err := trailing(rest); err != nil {
			return Value{}, err
		}
		return Value{Kind: KString, Str: v}, nil
	case s[0] == '[':
		return parseArray(s)
	}
	if i := strings.Index(s, "#"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	switch s {
	case "true":
		return Value{Kind: KBool, Bool: true}, nil
	case "false":
		return Value{Kind: KBool}, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return Value{}, fmt.Errorf("unsupported value %q, use a quoted string, integer, boolean or one-line array", s)
	}
	return Value{Kind: KInt, Int: n}, nil
}

func trailing(rest string) error {
	if r := strings.TrimSpace(rest); r != "" && !strings.HasPrefix(r, "#") {
		return fmt.Errorf("unexpected text after value: %q", r)
	}
	return nil
}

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

func parseArray(s string) (Value, error) {
	rest := strings.TrimSpace(s[1:])
	list := []string{}
	for {
		if strings.HasPrefix(rest, "]") {
			if err := trailing(rest[1:]); err != nil {
				return Value{}, err
			}
			return Value{Kind: KList, List: list}, nil
		}
		if !strings.HasPrefix(rest, `"`) {
			return Value{}, fmt.Errorf("arrays hold quoted strings on one line")
		}
		v, r, err := parseString(rest)
		if err != nil {
			return Value{}, err
		}
		list = append(list, v)
		rest = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(r), ","))
		if rest == "" {
			return Value{}, fmt.Errorf("unterminated array")
		}
	}
}
