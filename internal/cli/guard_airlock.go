package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/project"
)

// EnvAirlockMode is "block" (default) or "warn" (report, never block).
const EnvAirlockMode = "GITINCOGNITO_AIRLOCK_MODE"

var errTooLarge = errors.New("text is larger than the size cap")

// readCapped reads at most max bytes and fails instead of truncating, so an
// oversize input is never half scanned.
func readCapped(r io.Reader, max int) (string, error) {
	if r == nil {
		return "", errors.New("no input")
	}
	b, err := io.ReadAll(io.LimitReader(r, int64(max)+1))
	if err != nil {
		return "", err
	}
	if len(b) > max {
		return "", errTooLarge
	}
	return string(b), nil
}

// textScanner builds the content-only scanner for the project containing cwd.
// An unlinked folder gets an empty scanner, which reports clean.
func textScanner(c *Ctx, cwd string) (*guard.Scanner, string, string, error) {
	sc := &guard.Scanner{Th: guard.ThresholdsFromEnv()}
	_, p, err := linkedProject(c, project.Detect(cwd))
	if err != nil || p == nil {
		return sc, "", "none", err
	}
	sc.Words = p.Guard.Words
	state := "none"
	var notes string
	if notesLinked(*p) {
		ix, rebuilt, err := guard.Refresh(guard.IndexPath(c.Home, p.Name), notesDirOf(*p))
		if err != nil {
			return sc, "", state, err
		}
		sc.Idx, notes, state = ix, notesDirOf(*p), guard.StateFresh
		if rebuilt {
			state = "rebuilt"
		}
	}
	return sc, notes, state, nil
}

func guardCheckStdin(c *Ctx, kind string) error {
	if !guard.ValidTextKind(kind) {
		return fmt.Errorf("unknown --kind %q, use text, commit-msg, pr-body or command", kind)
	}
	text, err := readCapped(c.In, guard.StdinMaxBytes())
	if errors.Is(err, errTooLarge) {
		return fmt.Errorf("stdin is larger than %s (%d KB)", guard.EnvStdinMaxKB, guard.StdinMaxBytes()/1024)
	}
	if err != nil {
		return err
	}
	sc, notes, state, err := textScanner(c, c.Cwd)
	if err != nil {
		return err
	}
	rep := guard.Report{Schema: guard.ReportSchema, Mode: "stdin", Index: state, Findings: sc.Text(text, kind, notes)}
	if rep.Findings == nil {
		rep.Findings = []guard.Finding{}
	}
	rep.OK = len(rep.Findings) == 0
	return emitReport(c, rep)
}

// outgoing is one piece of text an agent is about to send somewhere.
type outgoing struct {
	label, kind, text string
}

type hookPayload struct {
	Cwd       string         `json:"cwd"`
	ToolName  string         `json:"tool_name"`
	ToolInput map[string]any `json:"tool_input"`
}

// bashRoutes picks the shell commands that can publish text. The whole command
// is scanned, so heredocs and inline flags are covered. Matching is loose on
// purpose: an extra scan costs little, a missed one is a leak.
var bashRoutes = []struct {
	label, kind string
	re          *regexp.Regexp
}{
	{"git commit", guard.TextKindCommitMsg, regexp.MustCompile(`\bgit\b[^;&|\n]*\b(commit|tag|notes)\b`)},
	{"git push", guard.TextKindCommand, regexp.MustCompile(`\bgit\b[^;&|\n]*\bpush\b`)},
	{"gh pr", guard.TextKindPRBody, regexp.MustCompile(`\bgh\s+pr\s+(create|edit|comment|review|merge)\b`)},
	{"gh issue", guard.TextKindPRBody, regexp.MustCompile(`\bgh\s+(issue|discussion)\s+(create|edit|comment)\b`)},
	{"gh release or gist", guard.TextKindPRBody, regexp.MustCompile(`\bgh\s+(release|gist)\s+(create|edit)\b`)},
	{"gh api", guard.TextKindCommand, regexp.MustCompile(`\bgh\s+api\b`)},
	{"curl or wget", guard.TextKindCommand, regexp.MustCompile(`\b(curl|wget)\b`)},
}

// fileRefs finds files whose content goes out with the command (body files,
// @file data). Unreadable or missing files are skipped, not blocked.
var fileRefs = []*regexp.Regexp{
	regexp.MustCompile(`(?:--body-file|--file|--input|--notes-file|--upload-file|-F|-T)(?:=|\s+)['"]?([^\s'"=]+)`),
	regexp.MustCompile(`(?:-d|-F|-f|--data[a-z-]*|--json|--form|--field|--raw-field)(?:=|\s+)['"]?[^@\s'"]*@([^\s'"]+)`),
}

// MCP tools are outbound when a token of the tool name is a write verb. Strong
// verbs also match as a prefix (sendmessage), weak ones only as a whole token
// so "address" or "input" never count.
var (
	mcpStrongVerbs = []string{"send", "post", "create", "update", "comment", "reply", "publish", "upload", "append", "schedule", "submit", "notify", "forward", "commit"}
	mcpWeakVerbs   = []string{"add", "put", "write", "edit", "insert", "share", "draft", "push", "set", "delete", "remove"}
	nameTokens     = regexp.MustCompile(`[A-Z]?[a-z0-9]+|[A-Z]+`)
)

// plainTools are built-in tools that send their input off the machine.
var plainTools = map[string]string{"WebFetch": "web fetch", "WebSearch": "web search"}

func stringLeaves(v any, out *[]string) {
	switch t := v.(type) {
	case string:
		*out = append(*out, t)
	case []any:
		for _, e := range t {
			stringLeaves(e, out)
		}
	case map[string]any:
		for _, e := range t {
			stringLeaves(e, out)
		}
	}
}

func isOutboundMCP(tool string) bool {
	if !strings.HasPrefix(tool, "mcp__") {
		return false
	}
	for _, tok := range nameTokens.FindAllString(tool[strings.LastIndex(tool, "__")+2:], -1) {
		tok = strings.ToLower(tok)
		if slices.Contains(mcpWeakVerbs, tok) {
			return true
		}
		for _, v := range mcpStrongVerbs {
			if strings.HasPrefix(tok, v) {
				return true
			}
		}
	}
	return false
}

// extractOutgoing lists the texts a tool call would send out. readFile loads a
// referenced file, or returns ok=false.
func extractOutgoing(pl hookPayload, readFile func(string) (string, bool)) []outgoing {
	var out []outgoing
	switch {
	case pl.ToolName == "Bash":
		cmd, _ := pl.ToolInput["command"].(string)
		for _, r := range bashRoutes {
			if r.re.MatchString(cmd) {
				out = append(out, outgoing{r.label, r.kind, cmd})
				for _, re := range fileRefs {
					for _, m := range re.FindAllStringSubmatch(cmd, -1) {
						if m[1] == "-" {
							continue
						}
						if txt, ok := readFile(m[1]); ok {
							out = append(out, outgoing{r.label + " file " + m[1], r.kind, txt})
						}
					}
				}
				break
			}
		}
	case plainTools[pl.ToolName] != "" || isOutboundMCP(pl.ToolName):
		label := plainTools[pl.ToolName]
		if label == "" {
			label = "mcp tool"
		}
		var leaves []string
		stringLeaves(pl.ToolInput, &leaves)
		if len(leaves) > 0 {
			out = append(out, outgoing{label, guard.TextKindText, strings.Join(leaves, "\n")})
		}
	}
	return out
}

// guardAirlock is a Claude Code PreToolUse hook: read the payload from stdin,
// scan the outgoing text, exit 2 with the reason on stderr to block the call.
func guardAirlock(c *Ctx, args []string) error {
	if err := c.flags("guard airlock").Parse(args); err != nil {
		return err
	}
	max := guard.StdinMaxBytes()
	raw, err := readCapped(c.In, max*4)
	if errors.Is(err, errTooLarge) {
		return airlockVerdict(c, "the tool call is larger than the size cap and was not scanned")
	}
	if err != nil {
		return err
	}
	var pl hookPayload
	if err := json.Unmarshal([]byte(raw), &pl); err != nil {
		return fmt.Errorf("airlock: hook payload is not valid JSON: %w", err)
	}
	cwd := c.Cwd
	if st, err := os.Stat(pl.Cwd); pl.Cwd != "" && err == nil && st.IsDir() {
		cwd = pl.Cwd
	}
	read := func(p string) (string, bool) {
		if !filepath.IsAbs(p) {
			p = filepath.Join(cwd, p)
		}
		if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() || st.Size() > int64(max) {
			return "", false
		}
		b, err := os.ReadFile(p)
		return string(b), err == nil
	}
	items := extractOutgoing(pl, read)
	if len(items) == 0 {
		return nil
	}
	sc, notes, _, err := textScanner(c, cwd)
	if err != nil {
		return err
	}
	for _, it := range items {
		if len(it.text) > max {
			return airlockVerdict(c, fmt.Sprintf("%s: text is larger than the size cap and was not scanned", it.label))
		}
		fs := sc.Text(it.text, it.kind, notes)
		if len(fs) == 0 {
			continue
		}
		var why []string
		seen := map[string]bool{}
		for _, f := range fs {
			switch {
			case f.Kind == guard.KindFingerprint && f.Path != "":
				why = append(why, "matches private note "+f.Path)
			case f.Kind == guard.KindFingerprint:
				why = append(why, "matches private notes")
			default:
				why = append(why, "contains a configured block word")
			}
		}
		var uniq []string
		for _, w := range why {
			if !seen[w] {
				seen[w] = true
				uniq = append(uniq, w)
			}
		}
		return airlockVerdict(c, fmt.Sprintf("%s (%s): text %s", pl.ToolName, it.label, strings.Join(uniq, ", ")))
	}
	return nil
}

func airlockVerdict(c *Ctx, msg string) error {
	if envvar.Get(EnvAirlockMode) == "warn" {
		fmt.Fprintf(c.Err, "git-incognito airlock: warning, %s\n", msg)
		return nil
	}
	fmt.Fprintf(c.Err, "git-incognito airlock: blocked, %s.\nNothing was sent. Remove the private content and retry.\n", msg)
	return quietExit{ExitUnsafe}
}

const airlockMatcher = "Bash|WebFetch|WebSearch|mcp__.*"

func airlockCommand(bin, home string) string {
	prefix := ""
	if home != "" {
		prefix = "GITINCOGNITO_HOME=" + shQuote(home) + " "
	}
	return prefix + shQuote(bin) + " guard airlock"
}

func isAirlockCommand(cmd string) bool {
	return strings.HasSuffix(cmd, " guard airlock")
}

// installAirlock adds one PreToolUse entry to the project-local settings file.
// It prints the entry first, never touches global settings and is idempotent.
func installAirlock(c *Ctx, root, bin, settings string, dry bool) error {
	if settings == "" {
		settings = filepath.Join(root, ".claude", "settings.local.json")
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.Clean(settings) == filepath.Join(home, ".claude", "settings.json") {
		return errors.New("refusing to edit global Claude settings, use a project-local file")
	}
	entry := map[string]any{
		"matcher": airlockMatcher,
		"hooks":   []any{map[string]any{"type": "command", "command": airlockCommand(bin, envvar.Get("GITINCOGNITO_HOME"))}},
	}
	shown, _ := json.MarshalIndent(map[string]any{"hooks": map[string]any{"PreToolUse": []any{entry}}}, "", "  ")
	fmt.Fprintf(c.Err, "airlock: will add this to %s\n%s\n", settings, shown)

	m := map[string]any{}
	raw, err := os.ReadFile(settings)
	if err == nil {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return fmt.Errorf("%s is not valid JSON: %w", settings, err)
		}
		obj, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s is not a JSON object, not touching it", settings)
		}
		m = obj
	}
	hooks := map[string]any{}
	if h, ok := m["hooks"]; ok {
		if hooks, ok = h.(map[string]any); !ok {
			return fmt.Errorf("%s: \"hooks\" is not an object, fix it by hand", settings)
		}
	}
	var pre []any
	if p, ok := hooks["PreToolUse"]; ok {
		if pre, ok = p.([]any); !ok {
			return fmt.Errorf("%s: \"hooks.PreToolUse\" is not a list, fix it by hand", settings)
		}
	}
	for _, e := range pre {
		em, _ := e.(map[string]any)
		hs, _ := em["hooks"].([]any)
		for _, h := range hs {
			hm, _ := h.(map[string]any)
			if cmd, _ := hm["command"].(string); isAirlockCommand(cmd) {
				c.Emit(map[string]any{"ok": true, "changed": false, "settings": settings}, "airlock hook already present in "+settings)
				return nil
			}
		}
	}
	if dry {
		c.Emit(map[string]any{"ok": true, "changed": false, "settings": settings}, "print only, nothing written")
		return nil
	}
	hooks["PreToolUse"] = append(pre, entry)
	m["hooks"] = hooks
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		return err
	}
	if raw != nil {
		if err := os.WriteFile(settings+".bak", raw, 0o600); err != nil {
			return err
		}
	}
	if err := writeAtomic(settings, append(out, '\n'), 0o644); err != nil {
		return err
	}
	if _, err := gitq(root, "check-ignore", "-q", settings); err != nil {
		fmt.Fprintf(c.Err, "airlock: %s is not git-ignored, keep it out of commits (it holds a local binary path)\n", settings)
	}
	c.Emit(map[string]any{"ok": true, "changed": true, "settings": settings}, "added airlock hook to "+settings)
	return nil
}
