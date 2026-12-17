# AI agents: plugin, hooks and snippets

Three pieces keep an agent away from your private notes. They need the `git-incognito` binary on `PATH`.

## Claude Code plugin

The plugin lives in `integrations/claude-plugin/` and has:

- a skill that tells the agent how to work with `.incognito/`,
- a `PreToolUse` hook that runs `git-incognito agent-hook`,
- an `.mcp.json` entry for the read-only MCP server.

Install it from a clone of this repo:

```sh
claude --plugin-dir ./integrations/claude-plugin
```

## The hook

`git-incognito agent-hook` reads one tool call on stdin and blocks it, with exit code 2 and the reason on stderr, when it would touch your private notes. It works with four agents. Pick yours with `--agent`:

| Agent | Flag | Hook event | Config file |
| --- | --- | --- | --- |
| Claude Code | `--agent claude` (default) | `PreToolUse` | `.claude/settings.json` or the plugin |
| Codex CLI | `--agent codex` | `PreToolUse` | `.codex/config.toml` |
| Cursor | `--agent cursor` | `beforeShellExecution`, `beforeReadFile` | `.cursor/hooks.json` |
| Gemini CLI | `--agent gemini` | `BeforeTool` | `.gemini/settings.json` |

Print the entry to paste into the config file:

```sh
git-incognito agent-hook --print-config codex
git-incognito agent-hook --print-config cursor
git-incognito agent-hook --print-config gemini
```

The hook never edits your agent config for you.

### What it blocks

| Tool call | Result |
| --- | --- |
| Any tool whose file or folder argument is inside the project `.incognito/` or the store (`~/.incognito`) | Blocked, exit 2 |
| Same, through a symlink that points into those folders | Blocked |
| A shell command that names `.incognito` (except a `git-incognito` call) | Blocked |
| Codex `apply_patch` that adds, updates, deletes or moves a file in `.incognito/` | Blocked |
| Cursor read with a note attached to the prompt | Blocked |
| `git commit` or `git push` while the guard finds leaks in the staged changes | Claude Code and Cursor ask you first. Codex and Gemini CLI hooks can only allow or deny, so the call is blocked. |

Real run in a linked project:

```sh
$ echo '{"tool_name":"Read","tool_input":{"file_path":".incognito/plan.md"}}' | git-incognito agent-hook; echo $?
git-incognito: blocked, this path is private (git-incognito). Use the git-incognito MCP tools to read notes.
2
$ echo '{"tool_name":"Read","tool_input":{"file_path":"README.md"}}' | git-incognito agent-hook; echo $?
0
```

### Limits

- The shell check is a text match. A command that builds the path from variables gets through.
- A malformed event is allowed, so a broken hook never locks the agent out.
- An event over `GITINCOGNITO_AGENT_HOOK_MAX_BYTES` (16 MiB) is blocked. Cursor sends the file content with a read, and a read the hook cannot inspect must not pass.
- Cursor fails open when a hook crashes or times out, unless you set `failClosed` on the hook. Gemini CLI and Codex warn and continue. Treat the hook as a guard rail. The git hooks and `guard check` remain the real backstop, see [guard.md](guard.md).
- The event formats come from each agent's own hook documentation and can change. Run `--print-config` again after you upgrade an agent.

## AGENTS.md snippet

```sh
git incognito agent-snippet >> AGENTS.local.md
git incognito agent-snippet --json
```

Prints a short block that tells any agent not to read `.incognito/`, to use the MCP tools, and to run the guard before a commit. Put it in a file the repo does not track, or in a tracked file if your team agrees. Adapters can also place it for you, see [adapters.md](adapters.md).

## MCP server config

`git incognito mcp config --client claude|cursor|generic` prints the entry for your client, see [mcp.md](mcp.md). The plugin ships the same entry in `.mcp.json`.
