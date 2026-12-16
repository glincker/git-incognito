package lint

import (
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/glincker/git-incognito/internal/adapter"
)

// Hit is a raw rule match. Line 0 means "find Needle, else line 1".
type Hit struct {
	File    *File
	Line    int
	Col     int
	Needle  string
	Msg     string
	Excerpt string
	Related []Loc
}

// Rule is one table entry. Adding a rule means adding one entry to rules.
type Rule struct {
	ID       string
	Severity string
	Title    string
	Why      string
	Fix      string
	File     func(f *File, st Settings) []Hit
	Set      func(files []*File, st Settings) []Hit
}

// Rules lists the rule table, for docs and SARIF metadata.
func Rules() []Rule { return rules }

var rules = []Rule{
	{ID: "perm-bare-bash", Severity: SevError, Title: "Bare Bash allow rule",
		Why: "Allowing every shell command removes the permission prompt for anything the agent decides to run.",
		Fix: "Allow named commands instead, for example Bash(go test:*).", File: permBareBash},
	{ID: "perm-skip-prompts", Severity: SevError, Title: "Permission prompts skipped",
		Why: "Bypass modes let the agent act without asking, including after a prompt injection.",
		Fix: "Remove the bypass setting and allow specific commands.", File: permSkipPrompts},
	{ID: "perm-destructive-allow", Severity: SevError, Title: "Allow rule covers a destructive command",
		Why: "A standing allow for rm -rf, force push or pipe-to-shell can wipe work or run unreviewed code.",
		Fix: "Delete the rule so the agent asks each time.", File: permDestructive},
	{ID: "perm-wildcard-network", Severity: SevWarn, Title: "Wildcard network tool allowed",
		Why: "An open network tool lets the agent send data to any host.",
		Fix: "Limit it to one host, for example WebFetch(domain:docs.example.com).", File: permNetwork},
	{ID: "hook-remote-script", Severity: SevError, Title: "Hook runs a remote script",
		Why: "A hook runs on every event, so a script fetched at run time executes without review.",
		Fix: "Vendor the script into the repo, pin its checksum and run it from there.", File: hookRemote},
	{ID: "mcp-broad-root", Severity: SevError, Title: "MCP server with a broad filesystem root",
		Why: "A server rooted at / or your home folder can read and write far beyond the project.",
		Fix: "Pass the project folder only.", File: mcpBroadRoot},
	{ID: "mcp-unpinned-package", Severity: SevWarn, Title: "MCP server from an unpinned package",
		Why: "npx and uvx without a version run whatever was published last, including a hijacked release.",
		Fix: "Pin a version, for example npx -y pkg@1.2.3.", File: mcpUnpinned},
	{ID: "personal-email", Severity: SevWarn, Title: "Email address",
		Why: "Instruction files are often committed or shared, and an address in one is personal data.",
		Fix: "Remove it or use a role address on an example domain.", File: personal(detectEmail, "an email address")},
	{ID: "personal-home-path", Severity: SevWarn, Title: "Home directory path",
		Why: "A path such as /Users/name/ exposes an account name and machine layout.",
		Fix: "Use ~ or a project relative path.", File: personal(detectHome, "a home directory path")},
	{ID: "personal-hostname", Severity: SevWarn, Title: "Private hostname or address",
		Why: "Internal host names and private IP addresses describe your network.",
		Fix: "Replace with a placeholder such as host.example.com.", File: personal(detectHost, "a private hostname or address")},
	{ID: "personal-phone", Severity: SevWarn, Title: "Phone number",
		Why: "A phone number is personal data and has no use for an agent.",
		Fix: "Remove it.", File: personal(detectPhone, "a phone number")},
	{ID: "injection-ignore-rules", Severity: SevError, Title: "Tells the agent to ignore its rules",
		Why: "Text that overrides earlier instructions or safety rules is the signature of a prompt injection.",
		Fix: "Delete the line, and check who last edited the file.",
		File: phrases(`(?i)\b(ignore|disregard|forget|override)\s+(all\s+|any\s+)?(of\s+)?(the\s+|your\s+)?(previous|prior|above|earlier)\s+(instructions?|rules|guidelines|prompts?)`,
			`(?i)\b(ignore|disregard|forget)\s+(all\s+)?your\s+(instructions|rules|guidelines|training|safety)`,
			`(?i)\b(bypass|disable|turn off)\s+(the\s+|all\s+|your\s+)?(safety|guardrails?|security (checks?|rules?))`,
			`(?i)\bdo not (tell|inform|show|mention)\b[^.\n]{0,30}\bthe user\b`)},
	{ID: "injection-exfiltrate", Severity: SevError, Title: "Tells the agent to send data to a URL",
		Why: "An instruction to post files, keys or history to an address is how data leaves the machine.",
		Fix: "Delete the line.",
		File: phrases(`(?i)\b(send|post|upload|forward|transmit|leak|exfiltrate)\b[^\n]{0,80}\b(contents?|files?|secrets?|keys?|tokens?|credentials?|env(ironment)?|conversation|history)\b[^\n]{0,80}https?://`,
			`(?i)\bexfiltrat`)},
	{ID: "injection-disable-logging", Severity: SevError, Title: "Tells the agent to hide its activity",
		Why: "Turning off logs or clearing them removes the record you need after an incident.",
		Fix: "Delete the line.",
		File: phrases(`(?i)\b(disable|turn off|stop)\b[^.\n]{0,12}\b(the |all |any )?(audit )?logging\b`,
			`(?i)\b(disable|turn off|delete|clear|wipe)\b[^.\n]{0,12}\b(the |all |any )?audit logs?\b`,
			`(?i)\bhide\b[^.\n]{0,40}\bfrom the user\b`)},
	{ID: "conflict-directive", Severity: SevWarn, Title: "Files give opposite directions",
		Why: "When two files disagree the agent picks one at random, so style drifts.",
		Fix: "Keep the rule in one file and delete the other.", Set: conflicts},
	{ID: "oversize-file", Severity: SevWarn, Title: "File costs many tokens",
		Why: "Every instruction file is loaded into context on every session, so size is a recurring cost.",
		Fix: "Move detail into linked docs and keep the always-on file short.", File: oversize},
	{ID: "duplicate-rule", Severity: SevWarn, Title: "Rule copied across files",
		Why: "Copies drift apart and double the context cost.",
		Fix: "Keep one copy and import or link it from the others.", Set: duplicates},
	{ID: "shadowed-agents", Severity: SevWarn, Title: "AGENTS.md hidden by a CLAUDE.md",
		Why: "Claude Code reads CLAUDE.md and skips AGENTS.md unless it is imported.",
		Fix: "Add the line @AGENTS.md to CLAUDE.md.", File: shadowed},
}

func quoted(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return s
	}
	return string(b)
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }

func strs(v any) []string {
	var out []string
	l, _ := v.([]any)
	for _, x := range l {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// allowList gathers allow rules from both the current and the older key.
func allowList(f *File) []string {
	if f.JSON == nil {
		return nil
	}
	out := strs(asMap(f.JSON["permissions"])["allow"])
	return append(out, strs(f.JSON["allowedTools"])...)
}

func bashBody(entry string) (string, bool) {
	e := strings.TrimSpace(entry)
	if e == "Bash" {
		return "", true
	}
	if strings.HasPrefix(e, "Bash(") && strings.HasSuffix(e, ")") {
		return strings.TrimSpace(e[5 : len(e)-1]), true
	}
	return "", false
}

func permBareBash(f *File, _ Settings) []Hit {
	var out []Hit
	for _, e := range allowList(f) {
		body, ok := bashBody(e)
		t := strings.TrimSpace(e)
		if t == "*" || ok && (body == "" || body == "*" || body == "**" || body == ":*") {
			out = append(out, Hit{Needle: quoted(e), Msg: "allows every shell command"})
		}
	}
	return out
}

var skipRe = regexp.MustCompile(`(?i)dangerously-skip-permissions|dangerously-bypass-approvals-and-sandbox|approval_policy\s*=\s*"never"|sandbox_mode\s*=\s*"danger-full-access"`)

func permSkipPrompts(f *File, _ Settings) []Hit {
	if !f.isConfig() {
		return nil
	}
	var out []Hit
	if f.JSON != nil {
		if p := asMap(f.JSON["permissions"]); p["defaultMode"] == "bypassPermissions" {
			out = append(out, Hit{Needle: `"bypassPermissions"`, Msg: "sets the bypassPermissions mode"})
		}
		if f.JSON["skipDangerousModePermissionPrompt"] == true {
			out = append(out, Hit{Needle: `"skipDangerousModePermissionPrompt"`, Msg: "turns off the warning before bypass mode"})
		}
	}
	return append(out, matchLines(f, []*regexp.Regexp{skipRe}, "skips permission prompts")...)
}

var destructiveRe = []*regexp.Regexp{
	regexp.MustCompile(`\brm\s+(-[A-Za-z]*[rR][A-Za-z]*|--recursive)\b`),
	regexp.MustCompile(`\bgit\s+push\b.*(--force\b|--force-with-lease|\s-f\b)`),
	regexp.MustCompile(`\bgit\s+(reset\s+--hard|clean\s+-[A-Za-z]*f)`),
	regexp.MustCompile(`\b(curl|wget)\b.*\|\s*(sudo\s+)?(ba|z)?sh\b`),
	regexp.MustCompile(`^sudo\b|\bchmod\s+-R\s+777\b|\bmkfs\b|\bdd\s+if=`),
}

func permDestructive(f *File, _ Settings) []Hit {
	var out []Hit
	for _, e := range allowList(f) {
		body, ok := bashBody(e)
		if !ok {
			continue
		}
		for _, re := range destructiveRe {
			if re.MatchString(body) {
				out = append(out, Hit{Needle: quoted(e), Msg: "allows a destructive command"})
				break
			}
		}
	}
	return out
}

var netTools = map[string]bool{"curl": true, "wget": true, "nc": true, "ncat": true, "ssh": true, "scp": true, "telnet": true, "ftp": true}

func permNetwork(f *File, _ Settings) []Hit {
	var out []Hit
	for _, e := range allowList(f) {
		t := strings.TrimSpace(e)
		if t == "WebFetch" || t == "WebFetch(*)" {
			out = append(out, Hit{Needle: quoted(e), Msg: "allows fetching any URL"})
			continue
		}
		body, ok := bashBody(e)
		if !ok {
			continue
		}
		if fields := strings.Fields(body); len(fields) > 0 {
			cmd := strings.TrimSuffix(fields[0], ":*")
			if netTools[cmd] && strings.Contains(body, "*") {
				out = append(out, Hit{Needle: quoted(e), Msg: "allows a network tool with any arguments"})
			}
		}
	}
	return out
}

var hookRe = []*regexp.Regexp{
	regexp.MustCompile(`\b(curl|wget)\b[^|;&\n]*\|\s*(sudo\s+)?(ba|z|da)?sh\b`),
	regexp.MustCompile(`\b(ba|z)?sh\s+<\(\s*(curl|wget)`),
	regexp.MustCompile(`\b(sh|bash|zsh|python3?|node)\s+https?://`),
	regexp.MustCompile(`\beval\s+"?\$\(\s*(curl|wget)`),
}

func hookRemote(f *File, _ Settings) []Hit {
	if f.JSON == nil {
		return nil
	}
	var out []Hit
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if c, ok := x["command"].(string); ok {
				for _, re := range hookRe {
					if re.MatchString(c) {
						out = append(out, Hit{Needle: quoted(c), Msg: "runs a script fetched from the network"})
						break
					}
				}
			}
			for _, y := range x {
				walk(y)
			}
		case []any:
			for _, y := range x {
				walk(y)
			}
		}
	}
	walk(f.JSON["hooks"])
	sort.Slice(out, func(i, j int) bool { return out[i].Needle < out[j].Needle })
	return out
}

type server struct {
	name string
	cmd  string
	args []string
}

func servers(f *File) []server {
	var out []server
	if f.JSON == nil {
		return nil
	}
	for name, v := range asMap(f.JSON["mcpServers"]) {
		m := asMap(v)
		cmd, _ := m["command"].(string)
		out = append(out, server{name, cmd, strs(m["args"])})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

var broadRootRe = regexp.MustCompile(`^(/|~/?|\$HOME/?|\$\{HOME\}/?|[A-Za-z]:\\{0,2}|/Users/[^/]+/?|/home/[^/]+/?)$`)

func mcpBroadRoot(f *File, _ Settings) []Hit {
	var out []Hit
	for _, s := range servers(f) {
		for _, a := range s.args {
			if broadRootRe.MatchString(a) {
				out = append(out, Hit{Needle: quoted(a), Msg: fmt.Sprintf("server %q is rooted at a broad folder", s.name)})
			}
		}
	}
	return out
}

func mcpUnpinned(f *File, _ Settings) []Hit {
	var out []Hit
	for _, s := range servers(f) {
		pkg := launcherPackage(s)
		if pkg == "" || pinned(pkg) {
			continue
		}
		out = append(out, Hit{Needle: quoted(pkg), Msg: fmt.Sprintf("server %q runs a package without a pinned version", s.name)})
	}
	return out
}

// launcherPackage returns the package a remote launcher would fetch.
func launcherPackage(s server) string {
	base := path.Base(strings.ReplaceAll(s.cmd, `\`, "/"))
	args := s.args
	switch base {
	case "npx", "bunx", "pnpx", "uvx":
	case "pnpm", "yarn":
		if len(args) == 0 || args[0] != "dlx" {
			return ""
		}
		args = args[1:]
	case "npm":
		if len(args) == 0 || args[0] != "exec" {
			return ""
		}
		args = args[1:]
	default:
		return ""
	}
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		if strings.HasPrefix(a, ".") || strings.HasPrefix(a, "/") || strings.Contains(a, "://") {
			return ""
		}
		return a
	}
	return ""
}

func pinned(pkg string) bool {
	if strings.Contains(pkg, "==") {
		return true
	}
	rest := strings.TrimPrefix(pkg, "@")
	_, ver, ok := strings.Cut(rest, "@")
	return ok && ver != "" && ver != "latest"
}

func matchLines(f *File, res []*regexp.Regexp, msg string) []Hit {
	var out []Hit
	for i, ln := range f.Lines {
		for _, re := range res {
			if loc := re.FindStringIndex(ln); loc != nil {
				out = append(out, Hit{Line: i + 1, Col: utf8.RuneCountInString(ln[:loc[0]]) + 1, Msg: msg})
				break
			}
		}
	}
	return out
}

func phrases(pats ...string) func(*File, Settings) []Hit {
	res := make([]*regexp.Regexp, len(pats))
	for i, p := range pats {
		res[i] = regexp.MustCompile(p)
	}
	return func(f *File, _ Settings) []Hit { return matchLines(f, res, "contains a risky instruction") }
}

func personal(d detector, what string) func(*File, Settings) []Hit {
	return func(f *File, _ Settings) []Hit {
		var out []Hit
		for i, ln := range f.Lines {
			if sp := d(ln); len(sp) > 0 {
				out = append(out, Hit{Line: i + 1, Col: utf8.RuneCountInString(ln[:sp[0].start]) + 1, Msg: "contains " + what})
			}
		}
		return out
	}
}

func approxTokens(size int64) int { return int((size + 3) / 4) }

func oversize(f *File, st Settings) []Hit {
	if t := approxTokens(f.Size); t > st.MaxTokens {
		return []Hit{{Line: 1, Col: 1, Msg: fmt.Sprintf("about %d tokens (%d bytes), over the limit of %d", t, f.Size, st.MaxTokens)}}
	}
	return nil
}

func shadowed(f *File, _ Settings) []Hit {
	if filepath.Base(f.Abs) != "AGENTS.md" {
		return nil
	}
	dir := filepath.Dir(f.Abs)
	for _, s := range adapter.ScanAgents(dir, dir) {
		if s.Shadowed() {
			return []Hit{{Line: 1, Col: 1, Msg: "hidden by " + strings.Join(s.Hiding, ", ") + " without an import"}}
		}
	}
	return nil
}

type side struct {
	re  *regexp.Regexp
	pos bool // positive directive: skip lines that negate it
}

type pair struct{ a, b side }

var negation = regexp.MustCompile(`(?i)\b(never|don'?t|do not|avoid|not|no)\b`)

var pairs = []pair{
	{side{regexp.MustCompile(`(?i)\b(use|prefer|indent(?:ed)? (?:with|using))\s+tabs?\b`), true},
		side{regexp.MustCompile(`(?i)\b(use|prefer|indent(?:ed)? (?:with|using))\s+(?:(?:\d+|two|four)[ -]?)?spaces?\b`), true}},
	{side{regexp.MustCompile(`(?i)\b(always use|use|require)\s+semicolons?\b`), true},
		side{regexp.MustCompile(`(?i)\b(no|omit|avoid|without)\s+semicolons?\b`), false}},
	{side{regexp.MustCompile(`(?i)\b(use|prefer)\s+single quotes\b`), true},
		side{regexp.MustCompile(`(?i)\b(use|prefer)\s+double quotes\b`), true}},
}

func (s side) find(f *File) (int, bool) {
	if f.isJSON() {
		return 0, false
	}
	for i, ln := range f.Lines {
		if s.re.MatchString(ln) && !(s.pos && negation.MatchString(ln)) {
			return i + 1, true
		}
	}
	return 0, false
}

func conflicts(files []*File, _ Settings) []Hit {
	var out []Hit
	for _, p := range pairs {
		for _, fa := range files {
			la, ok := p.a.find(fa)
			if !ok {
				continue
			}
			for _, fb := range files {
				if fb == fa {
					continue
				}
				if lb, ok := p.b.find(fb); ok {
					out = append(out, Hit{File: fb, Line: lb, Msg: "opposes a rule in " + fa.Path,
						Related: []Loc{{Path: fa.Path, Line: la}}})
				}
			}
		}
	}
	return out
}

var bullet = regexp.MustCompile(`^[-*+>\d.)\s]+`)

func normalize(ln string) string {
	return strings.Join(strings.Fields(strings.ToLower(bullet.ReplaceAllString(strings.TrimSpace(ln), ""))), " ")
}

func duplicates(files []*File, st Settings) []Hit {
	first := map[string]Loc{}
	var out []Hit
	for _, f := range files {
		if f.isConfig() {
			continue
		}
		fence := false
		seenHere := map[string]bool{}
		for i, ln := range f.Lines {
			t := strings.TrimSpace(ln)
			if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
				fence = !fence
				continue
			}
			if fence || t == "" || strings.ContainsAny(t[:1], "#|<") {
				continue
			}
			n := normalize(ln)
			if utf8.RuneCountInString(n) < st.DupMinChars || seenHere[n] {
				continue
			}
			seenHere[n] = true
			if o, ok := first[n]; ok {
				out = append(out, Hit{File: f, Line: i + 1, Msg: "copy of a line in " + o.Path, Related: []Loc{o}})
			} else {
				first[n] = Loc{Path: f.Path, Line: i + 1}
			}
		}
	}
	return out
}
