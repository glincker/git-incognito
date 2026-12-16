# Airlock

The airlock checks the text an AI agent is about to send out and blocks the call when it contains your private notes. It builds on the [leak guard](guard.md), which only sees commits and pushes. The airlock sees the agent's tool calls before they run.

## What it stops

- A commit message, PR or issue body, release text or API call that copies a private note.
- The same text sent through `curl`, a web search or fetch, or an MCP tool that writes (chat, tickets, mail, repos).
- A configured block word (`guard words add`) in any of those.

## How it works

1. Claude Code runs the hook before each matching tool call and passes a JSON payload on stdin (`tool_name`, `tool_input`, `cwd`). Format checked against the official hooks reference: https://code.claude.com/docs/en/hooks
2. `guard airlock` picks the outgoing text with a small table: Bash commands that run `git commit|tag|push`, `gh pr|issue|release|gist|api`, `curl` or `wget` (the whole command, so heredocs and inline flags count, plus files named by `--body-file`, `-F` or `@file`), MCP tools whose name holds a write verb (send, post, create, update, comment and so on), and `WebFetch` or `WebSearch`.
3. The text goes through the same content rules as `guard check`: fingerprint match thresholds and block words. Paths do not apply.
4. On a leak it prints the matching note path (never the note text, never a block word) to stderr and exits 2, which blocks the call. Clean input exits 0 and prints nothing.

`guard check --stdin [--kind text|commit-msg|pr-body|command]` runs the same scan on any text and prints the usual JSON report (`mode` is `stdin`, the note is in `path`). Exit codes: 0 clean, 2 leak, 1 error.

## Keyed index

Fingerprints are HMAC-SHA256 tags (first 8 bytes) made with a random per-project key stored in the state directory next to the index (`guard/<project>.key`, mode 0600), never in the repo or the notes. A stolen index file cannot be used to test guesses of note text. `guard index --keyed` forces it, `--rekey` replaces the key. An older unkeyed index stays readable and is rebuilt as keyed on the next check or sync.

## Install

```sh
git incognito guard install --airlock --print   # show the hook entry, write nothing
git incognito guard install --airlock           # add it to .claude/settings.local.json
```

The entry is printed before anything is written. It goes only into the project-local settings file (never global settings), keeps other settings and is safe to run twice. The file holds a local binary path, so keep it out of commits.

## Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `GITINCOGNITO_GUARD_STDIN_MAX_KB` | 256 | Largest text `check --stdin` and the airlock scan. |
| `GITINCOGNITO_AIRLOCK_MODE` | block | `warn` reports a leak but lets the call run. |
| `GITINCOGNITO_GUARD_KEYED` | 1 | `0` keeps new indexes unkeyed. |

The fingerprint thresholds and chunk settings from the guard page apply too.

## Limits

- It is a heuristic, not a guarantee. Reworded or paraphrased notes, and text shorter than the skip threshold, are not caught.
- Shell parsing is loose by design. A body built by another program, read from a pipe, or written after the check can slip through. A body file that does not exist yet is skipped.
- Oversize input fails closed: the call is blocked with a size cap message.
- Only Claude Code is covered. Codex and Cursor pre-tool hooks were not verified, so nothing is installed for them; the git hooks remain the backstop.
- The `tool_input` fields of MCP, `WebFetch` and `WebSearch` were not verified, so every string in them is scanned.
