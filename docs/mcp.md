# MCP server

`git incognito mcp serve` runs a small Model Context Protocol server over stdio. It lets an agent read the private notes of one linked project without the notes living in the repo.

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
| `read-only` (default) | `notes_status`, `notes_list`, `notes_read`, `notes_search`, `guard_check` |
| `standard` | the above plus `notes_write` and `sync` |

`sync` commits and pushes to the private notes remote and never forces a push. `notes_write` does not sync by itself.

Note: in this build `guard_check` always answers that the guard is not available through MCP. Run `git incognito guard check` in a terminal instead.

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

Unset, invalid or non-positive values fall back to the default. Note the prefix is `GITINCOGNITO_`, unlike the `GITINCOGNITOR_` prefix used elsewhere.

## Safety notes

- Read-only is the default, so an agent cannot change notes unless you opt in with `--mode standard`.
- Writes refuse binary content, oversized content, symlinks and git internals.
- Stdout carries only protocol messages. Status lines go to stderr.
- Unknown tool arguments are rejected instead of ignored.

## Limits

- One project per server process.
- Every read, listing and search is bounded by the limits above.
- Windows is untested.
