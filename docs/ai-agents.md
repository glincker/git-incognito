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

`git-incognito agent-hook` reads one Claude Code `PreToolUse` event on stdin.

| Tool call | Result |
| --- | --- |
| `Read`, `Edit`, `Write`, `MultiEdit`, `NotebookEdit`, `Grep`, `Glob` on a path inside the project `.incognito/` or the store (`~/.incognito`) | Blocked, exit 2 |
| Same tools on a symlink that points into those folders | Blocked |
| `Bash` command that names `.incognito` (except a `git-incognito` call) | Blocked |
| `Bash` `git commit` or `git push` while the guard finds leaks in the staged changes | The agent asks you first |

Real run in a linked project:

```sh
$ echo '{"tool_name":"Read","tool_input":{"file_path":".incognito/plan.md"}}' | git-incognito agent-hook; echo $?
git-incognito: blocked, this path is private (git-incognito). Use the git-incognito MCP tools to read notes.
2
$ echo '{"tool_name":"Read","tool_input":{"file_path":"README.md"}}' | git-incognito agent-hook; echo $?
0
```

Limits: the shell check is a text match, so a command that builds the path from variables gets through. A malformed event is allowed, so a broken hook never locks the agent out. The git hooks and `guard check` remain the real backstop, see [guard.md](guard.md).

## AGENTS.md snippet

```sh
git incognito agent-snippet >> AGENTS.local.md
git incognito agent-snippet --json
```

Prints a short block that tells any agent not to read `.incognito/`, to use the MCP tools, and to run the guard before a commit. Put it in a file the repo does not track, or in a tracked file if your team agrees. Adapters can also place it for you, see [adapters.md](adapters.md).

## MCP server config

`git incognito mcp config --client claude|cursor|generic` prints the entry for your client, see [mcp.md](mcp.md). The plugin ships the same entry in `.mcp.json`.
