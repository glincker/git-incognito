package pack

import (
	"regexp"
	"strconv"
	"strings"
)

// Section is one heading delimited slice of a note.
type Section struct {
	Path    string `json:"path"`
	Heading string `json:"heading"`
	Line    int    `json:"line"`
	Text    string `json:"-"`
	Pinned  bool   `json:"pinned,omitempty"`
	Mtime   int64  `json:"-"`
}

// FileMeta is what the front matter and canary filter found in one note.
type FileMeta struct {
	Private  bool
	Priority int
	Canaries int
}

var headingRe = regexp.MustCompile(`^(#{1,6})[ \t]+(.+?)[ \t#]*$`)

// parseFront reads simple key: value lines of a leading --- block and returns
// the body offset in lines.
func parseFront(lines []string) (meta FileMeta, skip int) {
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t") != "---" {
		return meta, 0
	}
	for i := 1; i < len(lines); i++ {
		l := strings.TrimRight(lines[i], " \t")
		if l == "---" {
			return meta, i + 1
		}
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.Trim(strings.TrimSpace(v), `"'`)
		switch k {
		case "priority":
			if n, err := strconv.Atoi(v); err == nil {
				meta.Priority = n
			}
		case "private":
			meta.Private = strings.EqualFold(v, "never")
		}
	}
	return FileMeta{}, 0
}

// Split cuts one note into sections by heading path. Lines matching the canary
// pattern are dropped before anything else sees them.
func (c Config) Split(path, content string) ([]Section, FileMeta) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	meta, skip := parseFront(lines)
	var secs []Section
	var stack []string
	var levels []int
	var cur []string
	curHead, curLine := "", skip+1
	inFence := false
	flush := func() {
		text := strings.TrimRight(strings.Join(cur, "\n"), " \t\n")
		body := strings.TrimSpace(text)
		if body != "" && !(strings.HasPrefix(body, "#") && !strings.Contains(body, "\n")) {
			secs = append(secs, Section{Path: path, Heading: curHead, Line: curLine, Text: text, Pinned: meta.Priority == 1})
		}
		cur = nil
	}
	for i := skip; i < len(lines); i++ {
		l := lines[i]
		if c.canary != nil && c.canary.MatchString(l) {
			meta.Canaries++
			continue
		}
		t := strings.TrimLeft(l, " ")
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
		}
		if m := headingRe.FindStringSubmatch(l); m != nil && !inFence {
			flush()
			lv := len(m[1])
			for len(levels) > 0 && levels[len(levels)-1] >= lv {
				levels, stack = levels[:len(levels)-1], stack[:len(stack)-1]
			}
			levels, stack = append(levels, lv), append(stack, m[2])
			curHead, curLine = strings.Join(stack, " > "), i+1
		}
		cur = append(cur, l)
	}
	flush()
	return secs, meta
}

// Slug is a GitHub style anchor for a heading path's last element.
func Slug(heading string) string {
	if i := strings.LastIndex(heading, " > "); i >= 0 {
		heading = heading[i+3:]
	}
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '-':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// Label names a section for humans: the path, plus its heading path when it has one.
func (s Section) Label() string {
	if s.Heading == "" {
		return s.Path
	}
	return s.Path + " > " + s.Heading
}

func (s Section) pointer() string {
	if s.Heading == "" {
		return s.Path
	}
	return s.Path + "#" + Slug(s.Heading)
}
