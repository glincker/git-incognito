package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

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

type hookEvent struct {
	ToolName  string `json:"tool_name"`
	Cwd       string `json:"cwd"`
	ToolInput struct {
		FilePath     string `json:"file_path"`
		Path         string `json:"path"`
		NotebookPath string `json:"notebook_path"`
		Command      string `json:"command"`
	} `json:"tool_input"`
}

var (
	gitShipRe  = regexp.MustCompile(`(^|[\s;&|(])git\s+(-[^\s]+\s+)*(commit|push)\b`)
	ownToolRe  = regexp.MustCompile(`^\s*(git[ -]incognito)\b`)
	notesDirRe = regexp.MustCompile(`(^|[\s'"=/])\.incognito(/|\s|'|"|$)`)
)

// cmdAgentHook is a Claude Code PreToolUse hook. Exit 2 blocks the tool call.
// A malformed event allows the call: a broken hook must not lock the agent out.
func cmdAgentHook(c *Ctx, args []string) error {
	var ev hookEvent
	b, err := io.ReadAll(io.LimitReader(c.In, 1<<20))
	if err != nil || json.Unmarshal(b, &ev) != nil {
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

	switch ev.ToolName {
	case "Read", "Edit", "Write", "MultiEdit", "NotebookEdit", "Grep", "Glob":
		for _, p := range []string{ev.ToolInput.FilePath, ev.ToolInput.NotebookPath, ev.ToolInput.Path} {
			if p != "" && insideAny(cwd, p, protected) {
				return hookDeny(c, "this path is private (git-incognito). Use the git-incognito MCP tools to read notes.")
			}
		}
	case "Bash":
		cmd := ev.ToolInput.Command
		if notesDirRe.MatchString(cmd) && !ownToolRe.MatchString(cmd) {
			return hookDeny(c, "this command touches the private .incognito folder (git-incognito). Use the MCP tools or git-incognito commands.")
		}
		if gitShipRe.MatchString(cmd) && info.IsGit {
			rep, err := buildGuardReport(c, info, "")
			if err == nil && !rep.OK {
				reason := fmt.Sprintf("git-incognito guard found %d finding(s) in the staged changes. Run: git-incognito guard check --staged", len(rep.Findings))
				out := map[string]any{"hookSpecificOutput": map[string]any{
					"hookEventName":            "PreToolUse",
					"permissionDecision":       "ask",
					"permissionDecisionReason": reason,
				}}
				enc, _ := json.Marshal(out)
				fmt.Fprintln(c.Out, string(enc))
			}
		}
	}
	return nil
}

func hookDeny(c *Ctx, msg string) error {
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
