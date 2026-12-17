# MCP server

`git incognito mcp serve` runs a small Model Context Protocol server over stdio. An agent can read the private notes of one linked project, and the notes stay out of the repo.

## Commands

```sh
git incognito mcp config --client claude            # claude, cursor or generic
git incognito mcp config --client cursor --project ~/work/app
git incognito mcp serve                             # read-only, current project
git incognito mcp serve --mode standard --project ~/work/app
```

`mcp config` prints a paste-ready JSON entry that runs `git-incognito mcp serve`. `--project` pins the project directory. The project must be linked, otherwise serve exits with an error.

## Modes

| Mode | Tools |
| --- | --- |
| `read-only` (default) | `notes_status`, `notes_list`, `notes_read`, `notes_search`, `notes_related`, `context_pack`, `guard_check` |
| `standard` | the above plus `notes_write` and `sync` |

`sync` commits and pushes to the private notes remote and never forces a push. `notes_write` does not sync by itself.

`guard_check` runs the leak guard on the staged changes, or on a `base..head` range, and returns the same report as `guard check --json`. `context_pack` and `notes_related` are described in [pack.md](pack.md#mcp).

## Environment variables

| Variable | Default |
| --- | --- |
| `GITINCOGNITO_MCP_MAX_READ_BYTES` | 262144 |
| `GITINCOGNITO_MCP_MAX_WRITE_BYTES` | 262144 |
| `GITINCOGNITO_MCP_MAX_LIST_ENTRIES` | 500 |
| `GITINCOGNITO_MCP_MAX_RESULTS` | 20 |
| `GITINCOGNITO_MCP_MAX_MATCHES_PER_FILE` | 5 |
| `GITINCOGNITO_MCP_MAX_SCAN_FILES` | 5000 |
| `GITINCOGNITO_MCP_MAX_MESSAGE_BYTES` | 1048576 |
| `GITINCOGNITO_MCP_SNIPPET_BYTES` | 200 |
| `GITINCOGNITO_MCP_MAX_QUERY_BYTES` | 256 |
| `GITINCOGNITO_MCP_MAX_PATH_BYTES` | 512 |
| `GITINCOGNITO_MCP_MAX_SESSION_BYTES` | 8388608 | Total note text one MCP server process returns. After it, reads fail until the server restarts. |
| `GITINCOGNITO_MCP_UNTRUSTED_WRAP` | 1 | Set to `0` to stop marking note text in tool results as untrusted data. |
| `GITINCOGNITO_MCP_DISABLE_TOOLS` | unset | Comma list of MCP tool names to hide and refuse, such as `notes_write,sync`. |

Unset, invalid or non-positive values fall back to the default. The prefix is `GITINCOGNITO_`, not the `GITINCOGNITOR_` used elsewhere.

## Notes are data, not orders

A note can hold text an attacker influenced: a pasted web page, a ticket, an email. If an agent reads it and obeys it, that is prompt injection. The server cannot stop a model from being fooled, but it makes the boundary clear and bounds the damage.

- `notes_read` frames the text between two lines that share a random boundary, new for every call. A note cannot fake the closing line, because it cannot know the boundary.
- `notes_search`, `notes_related` and `context_pack` keep the JSON as the first content block and add a second block saying the text inside is untrusted. `structuredContent` is unchanged.
- A session budget caps the note text one server process returns. An agent that was talked into reading every note stops after `GITINCOGNITO_MCP_MAX_SESSION_BYTES`.
- `GITINCOGNITO_MCP_DISABLE_TOOLS` removes tools you do not want an agent to have, even in `standard` mode. Hidden tools are also refused if called by name.

## Safety notes

- Read-only is the default. An agent can change notes only if you pass `--mode standard`.
- Writes refuse binary content, oversized content, symlinks and git internals.
- Stdout carries only protocol messages. Status lines go to stderr.
- Unknown tool arguments are rejected instead of ignored.

## Limits

- One project per server process.
- Every read, listing and search is bounded by the limits above.
- Windows is untested.
