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
	"strconv"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/project"
)

func init() {
	commands["agent-snippet"] = cmdAgentSnippet
	commands["agent-hook"] = cmdAgentHook
}

const agentSnippetText = `## Private notes (git-incognito)

This project keeps private notes in ` + "`.incognito/`" + `. They are not part of the repo.

- Do not read, edit, copy or quote files under ` + "`.incognito/`" + ` with file or shell tools.
- To read notes, use the git-incognito MCP server (notes_search, notes_read, context_pack) if it is configured.
- Never paste note contents into code, comments, commit messages or pull request text.
- Before a commit or push, run ` + "`git-incognito guard check --staged`" + ` and fix every finding.
`

func cmdAgentSnippet(c *Ctx, args []string) error {
	fs := c.flags("agent-snippet")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if c.JSON {
		c.Emit(map[string]any{"ok": true, "snippet": agentSnippetText}, "")
		return nil
	}
	fmt.Fprint(c.Out, agentSnippetText)
	return nil
}

var (
	gitShipRe  = regexp.MustCompile(`(^|[\s;&|(])git\s+(-[^\s]+\s+)*(commit|push)\b`)
	ownToolRe  = regexp.MustCompile(`^\s*(git[ -]incognito)\b`)
	notesDirRe = regexp.MustCompile(`(^|[\s'"=/\\])\.incognito(/|\\|\s|'|"|$)`)
)

// agentHookMaxBytes caps the event read from stdin. Cursor sends the whole
// file with a read, so the cap is generous. An event over it is blocked,
// because an event the hook cannot read must not let a private read through.
func agentHookMaxBytes() int64 {
	if n, err := strconv.ParseInt(envvar.Get("GITINCOGNITO_AGENT_HOOK_MAX_BYTES"), 10, 64); err == nil && n > 0 {
		return n
	}
	return 16 << 20
}

// cmdAgentHook is a PreToolUse style hook for Claude Code, Codex, Cursor and
// Gemini CLI. Exit 2 blocks the tool call. A malformed event allows the call:
// a broken hook must not lock the agent out.
func cmdAgentHook(c *Ctx, args []string) error {
	fs := c.flags("agent-hook")
	agent := fs.String("agent", agentClaude, "agent protocol: claude, codex, cursor or gemini")
	printCfg := fs.String("print-config", "", "print the hook config for claude, codex, cursor or gemini and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *printCfg != "" {
		path, body, ok := agentConfig(*printCfg)
		if !ok {
			return fmt.Errorf("unknown agent %q, use %s", *printCfg, strings.Join(agentNames, ", "))
		}
		c.Emit(map[string]any{"ok": true, "agent": *printCfg, "path": path, "config": body}, strings.TrimRight(body, "\n"))
		return nil
	}
	if !slices.Contains(agentNames, *agent) {
		return fmt.Errorf("unknown agent %q, use %s", *agent, strings.Join(agentNames, ", "))
	}
	limit := agentHookMaxBytes()
	b, err := io.ReadAll(io.LimitReader(c.In, limit+1))
	if err != nil {
		return nil
	}
	if int64(len(b)) > limit {
		return hookDeny(c, *agent, "the tool event is too large to inspect.")
	}
	ev, ok := parseAgentEvent(b)
	if !ok {
		return nil
	}
	cwd := ev.Cwd
	if cwd == "" {
		cwd = c.Cwd
	}
	info := project.Detect(cwd)
	root := info.Root
	if root == "" {
		root = cwd
	}
	protected := []string{c.Home, filepath.Join(root, ".incognito")}

	for _, p := range ev.Paths {
		if insideAny(cwd, p, protected) {
			return hookDeny(c, *agent, "this path is private (git-incognito). Use the git-incognito MCP tools to read notes.")
		}
	}
	for _, g := range ev.Globs {
		if notesGlobRe.MatchString(g) || insideAny(cwd, g, protected) {
			return hookDeny(c, *agent, "this pattern reaches the private .incognito folder (git-incognito). Use the git-incognito MCP tools to read notes.")
		}
	}
	cmd := ev.Command
	if cmd != "" && notesDirRe.MatchString(cmd) && !ownToolRe.MatchString(cmd) {
		return hookDeny(c, *agent, "this command touches the private .incognito folder (git-incognito). Use the MCP tools or git-incognito commands.")
	}
	if cmd != "" && gitShipRe.MatchString(cmd) && info.IsGit {
		rep, err := buildGuardReport(c, info, "")
		if err != nil {
			return hookAsk(c, *agent, "git-incognito guard could not run: "+err.Error())
		}
		if !rep.OK {
			reason := fmt.Sprintf("git-incognito guard found %d finding(s) in the staged changes. Run: git-incognito guard check --staged", len(rep.Findings))
			return hookAsk(c, *agent, reason)
		}
	}
	return hookAllow(c, *agent)
}

// hookAsk asks the user where the agent has an ask decision, and blocks where
// it does not (Codex and Gemini CLI hooks can only allow or deny).
func hookAsk(c *Ctx, agent, reason string) error {
	switch agent {
	case agentClaude:
		out := map[string]any{"hookSpecificOutput": map[string]any{
			"hookEventName":            "PreToolUse",
			"permissionDecision":       "ask",
			"permissionDecisionReason": reason,
		}}
		enc, _ := json.Marshal(out)
		fmt.Fprintln(c.Out, string(enc))
		return nil
	case agentCursor:
		enc, _ := json.Marshal(map[string]string{"permission": "ask", "user_message": reason, "agent_message": reason})
		fmt.Fprintln(c.Out, string(enc))
		return nil
	}
	return hookDeny(c, agent, reason)
}

// hookAllow prints the allow answer Cursor and Gemini CLI parse. Cursor
// blocks a permission hook that prints nothing, so this is not optional.
func hookAllow(c *Ctx, agent string) error {
	switch agent {
	case agentCursor:
		fmt.Fprintln(c.Out, `{"permission":"allow"}`)
	case agentGemini:
		fmt.Fprintln(c.Out, `{"decision":"allow"}`)
	}
	return nil
}

// hookDeny blocks with exit 2 and the reason on stderr, which Claude Code,
// Codex, Cursor and Gemini CLI all read as a deny.
func hookDeny(c *Ctx, agent, msg string) error {
	fmt.Fprintln(c.Err, "git-incognito: blocked, "+msg)
	return quietExit{ExitUnsafe}
}

// insideAny reports whether p, with symlinks resolved, is inside any dir.
func insideAny(cwd, p string, dirs []string) bool {
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	rp := resolveLoose(p)
	for _, d := range dirs {
		if d == "" {
			continue
		}
		rd := resolveLoose(d)
		rel, err := filepath.Rel(rd, rp)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// resolveLoose resolves symlinks of the longest existing prefix, so a path
// that does not exist yet (a Write target) is still placed correctly.
func resolveLoose(p string) string {
	p = filepath.Clean(p)
	var tail []string
	for cur := p; ; cur = filepath.Dir(cur) {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{r}, tail...)
			return filepath.Join(parts...)
		} else if !errors.Is(err, os.ErrNotExist) || filepath.Dir(cur) == cur {
			return p
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
	}
}
