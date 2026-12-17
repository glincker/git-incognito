package cli

import (
	"encoding/json"
	"regexp"
	"strings"
)

// agentEvent is what the hook needs from any agent's tool call: the working
// directory, the paths the call touches and the shell command, if any.
type agentEvent struct {
	Tool    string
	Cwd     string
	Command string
	Paths   []string
	// Globs are pattern arguments such as a glob or a list of includes. They
	// cannot be resolved to one path, so they are matched by text.
	Globs []string
}

// agentPathKeys are the argument names agents use for a file or folder.
var agentPathKeys = []string{"file_path", "notebook_path", "path", "absolute_path", "dir_path", "target_file", "filePath"}

// agentGlobKeys are pattern style arguments. Gemini read_many_files takes
// paths and include as lists, Claude Code Glob and Grep take pattern and glob.
var agentGlobKeys = []string{"paths", "include", "pattern", "glob"}

var notesGlobRe = regexp.MustCompile(`(^|[/\\*{,])\.incognito([/\\*},]|$)`)

var patchPathRe = regexp.MustCompile(`(?m)^\*\*\* (?:Add File|Update File|Delete File|Move to): (.+)$`)

// parseAgentEvent reads the JSON an agent hook gets on stdin. Claude Code,
// Codex and Gemini CLI send tool_name and tool_input. Cursor sends the
// arguments at the top level (beforeShellExecution, beforeReadFile) or the
// same pair for preToolUse. Both shapes are read, so one parser serves all.
func parseAgentEvent(b []byte) (agentEvent, bool) {
	var top map[string]any
	if json.Unmarshal(b, &top) != nil {
		return agentEvent{}, false
	}
	ev := agentEvent{Tool: str(top["tool_name"]), Cwd: str(top["cwd"])}
	sources := []map[string]any{top}
	if in, ok := top["tool_input"].(map[string]any); ok {
		sources = append(sources, in)
	}
	for _, m := range sources {
		for _, k := range agentPathKeys {
			if s := str(m[k]); s != "" {
				ev.Paths = append(ev.Paths, s)
			}
		}
		for _, k := range agentGlobKeys {
			ev.Globs = append(ev.Globs, stringList(m[k])...)
		}
		if ev.Command == "" {
			ev.Command = commandText(m["command"])
		}
	}
	if atts, ok := top["attachments"].([]any); ok {
		for _, a := range atts {
			if m, ok := a.(map[string]any); ok {
				if s := str(m["file_path"]); s != "" {
					ev.Paths = append(ev.Paths, s)
				}
			}
		}
	}
	if strings.Contains(ev.Command, "*** ") {
		for _, m := range patchPathRe.FindAllStringSubmatch(ev.Command, -1) {
			ev.Paths = append(ev.Paths, strings.TrimSpace(m[1]))
		}
	}
	return ev, true
}

// stringList reads a string or a list of strings.
func stringList(v any) []string {
	switch t := v.(type) {
	case string:
		if t != "" {
			return []string{t}
		}
	case []any:
		var out []string
		for _, p := range t {
			if s, ok := p.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// commandText reads a command given as a string or as an argv list.
func commandText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, p := range t {
			if s, ok := p.(string); ok {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " ")
	}
	return ""
}

// Agent names accepted by agent-hook --agent.
const (
	agentClaude = "claude"
	agentCodex  = "codex"
	agentCursor = "cursor"
	agentGemini = "gemini"
)

var agentNames = []string{agentClaude, agentCodex, agentCursor, agentGemini}

// agentConfig returns a paste-ready hook entry for an agent. Every command
// blocks with exit code 2, which all four agents treat as a deny.
func agentConfig(agent string) (path, body string, ok bool) {
	cmd := "git-incognito agent-hook --agent " + agent
	switch agent {
	case agentClaude:
		return ".claude/settings.json", `{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|Bash",
        "hooks": [{ "type": "command", "command": "git-incognito agent-hook" }]
      }
    ]
  }
}
`, true
	case agentCodex:
		return ".codex/config.toml", `[[hooks.PreToolUse]]
matcher = "Bash|apply_patch"

[[hooks.PreToolUse.hooks]]
type = "command"
command = "` + cmd + `"
timeout = 10
`, true
	case agentCursor:
		return ".cursor/hooks.json", `{
  "version": 1,
  "hooks": {
    "beforeShellExecution": [{ "command": "` + cmd + `" }],
    "beforeReadFile": [{ "command": "` + cmd + `" }]
  }
}
`, true
	case agentGemini:
		return ".gemini/settings.json", `{
  "hooks": {
    "BeforeTool": [
      {
        "matcher": "*",
        "hooks": [
          { "name": "git-incognito", "type": "command", "command": "` + cmd + `", "timeout": 10000 }
        ]
      }
    ]
  }
}
`, true
	}
	return "", "", false
}
