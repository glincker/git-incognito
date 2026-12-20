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

## MCP setup per client

Every client runs the same command: `git-incognito mcp serve`. Add `"--project", "/home/me/work/app"` to the args (or `--project /home/me/work/app` on a command line) when the client does not start the server inside the project folder. Checked against each client's current docs on 2026-12-20.

### Claude Code

```sh
claude mcp add --transport stdio git-incognito -- git-incognito mcp serve
```

Add `--scope project` to write `.mcp.json` at the repo root, which the team would see. Leave it off to keep the entry private to you (the default is `local`).

### Codex CLI

```sh
codex mcp add git-incognito -- git-incognito mcp serve
```

This writes `~/.codex/config.toml`. The same entry by hand:

```toml
[mcp_servers.git-incognito]
command = "git-incognito"
args = ["mcp", "serve"]
```

### Cursor

`~/.cursor/mcp.json` (all projects) or `.cursor/mcp.json` (one project, keep it untracked):

```json
{
  "mcpServers": {
    "git-incognito": { "command": "git-incognito", "args": ["mcp", "serve"] }
  }
}
```

### Gemini CLI

```sh
gemini mcp add git-incognito git-incognito mcp serve
```

By hand, in `~/.gemini/settings.json` (user) or `.gemini/settings.json` (project):

```json
{
  "mcpServers": {
    "git-incognito": { "command": "git-incognito", "args": ["mcp", "serve"] }
  }
}
```

### VS Code (Copilot agent mode)

Run `MCP: Add Server` from the Command Palette, choose Command (stdio) and enter `git-incognito mcp serve`. Or edit the user file `~/.copilot/mcp-config.json`:

```json
{
  "mcpServers": {
    "git-incognito": { "type": "stdio", "command": "git-incognito", "args": ["mcp", "serve"] }
  }
}
```

The older `.vscode/mcp.json` file uses a `servers` key instead of `mcpServers`. VS Code now marks it deprecated for new setups.

### Zed

Open the settings file (`zed: open settings file`) and add:

```json
{
  "context_servers": {
    "git-incognito": { "command": "git-incognito", "args": ["mcp", "serve"], "env": {} }
  }
}
```

You can also use Settings, AI, MCP Servers, Add Local Server.

### Cline

Open the Cline panel, MCP Servers, Configure, Configure MCP Servers. Add under `mcpServers` in `cline_mcp_settings.json` (the Cline CLI keeps it at `~/.cline/data/settings/cline_mcp_settings.json`):

```json
{
  "mcpServers": {
    "git-incognito": { "command": "git-incognito", "args": ["mcp", "serve"] }
  }
}
```

### Continue

Create `.continue/mcpServers/git-incognito.yaml` in the workspace (keep it untracked). MCP tools work in agent mode only.

```yaml
name: git-incognito
version: 0.0.1
schema: v1
mcpServers:
  - name: git-incognito
    type: stdio
    command: git-incognito
    args:
      - mcp
      - serve
```

### Roo Code

Roo Code pane, MCP icon, Edit Project MCP. That opens `.roo/mcp.json` (Edit Global MCP opens the user file):

```json
{
  "mcpServers": {
    "git-incognito": { "command": "git-incognito", "args": ["mcp", "serve"] }
  }
}
```

### Windsurf

Not verified. Windsurf's MCP docs now redirect to a Devin page that lists `.devin/mcp_config.json` and `~/.config/devin/mcp_config.json` but shows no stdio example for Windsurf itself, and the older `~/.codeium/windsurf/mcp_config.json` path is no longer documented. Use `mcp config --client generic` and paste it where your Windsurf version expects `mcpServers`.

### Limits

- Client config formats change often. Re-check the client's docs after an upgrade.
- Project files such as `.mcp.json`, `.cursor/mcp.json`, `.continue/` and `.roo/` are tracked unless you ignore them. Prefer the user-level file in a shared repo.
- Only Windsurf is unverified. The other nine were checked against their own docs.
- The server stays read-only unless you add `--mode standard`, see [mcp.md](mcp.md).

## MCP server config
