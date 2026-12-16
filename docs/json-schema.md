# JSON output

Add `--json` to a command and it prints one JSON document on stdout. Scripts, the Go package ([sdk.md](sdk.md)) and the Node wrapper read this output, so the field names listed here are pinned by a test (`internal/cli/json_golden_test.go`). A rename or removal fails CI.

This page was written from the code, command by command. Commands that are not listed print `ok` plus a few fields; run them with `--json` to see them.

## Rules

- Exit code 0 is success, 1 is an error, 2 is "unsafe, needs a human" (a leak or a secret was found, or a state the tool will not touch).
- Success output has a top level `ok: true` for commands that print an object. Commands that list rows (`status`, `sync`, `pull`, `doctor`, `worktree status`) print a JSON array and have no top level `ok`.
- Any failure prints this envelope on stdout (and nothing on stderr) in `--json` mode:

  ```json
  {"code":1,"error":"<path> is not linked, run: git incognito link","ok":false}
  ```

- New fields may be added in any release. Existing fields keep their name and type. Fields marked "optional" are left out when empty (`omitempty`).
- Reports that carry `schema` use an integer (`guard check`, `guard scan`, `pack`, `lint`, `canary`, `policy`) or a string (`adapters`, `attest`). The number changes only when a field is removed or its meaning changes.
- Output never contains the text of a private note, except `pack`, whose job is to return note sections.

## version

`version`, `commit`, `date`, `go_version` (all strings).

## status

An array, one row per project. `name`, `path`, `linked`, `dirty`, `ahead`, `behind`, `diverged`. Optional: `hidden`, `merging`, `conflicts` (array of paths), `last_sync` (RFC 3339), `error`.

## sync, pull

An array, one row per project: `name`, `committed`, `pushed`. Optional: `pulled` (`up-to-date`, `fast-forward`, `merged`, `conflict`, `no-remote`), `skipped`, `error`, `ahead`, `behind`, `conflicts`, `copies`, `kept`, `dry_run` (pull only).

## guard check

`schema`, `ok`, `mode` (`staged`, `range` or `stdin`), `index` (`none`, `fresh`, `rebuilt`), `findings`.

Each finding: `kind` (`notes-path`, `blocked-path`, `managed-path`, `fingerprint`, `block-word`), `detail`. Optional: `path`, `ref` (commit, or the text kind for stdin). A finding never echoes a block word or note text.

Exit code 2 when `ok` is false, and the report is still printed.

## guard scan

`schema`, `ok`, `mode` (`agent-files`, `staged`, `history`, joined with `+`), `findings`, `files_scanned`. Optional: `revisions_scanned`, `truncated`.

Each finding: `kind`, `severity`, `path`, `fix`. Optional: `line`, `commit`, `context`, `preview` (redacted). Exit code 2 when `ok` is false.

## guard index

`ok`, `project`, `fingerprints`, `keyed`, `notes`, `skipped` (array of note paths with no fingerprints).

## guard words list, guard block list

`ok` plus `words` or `block`: an array of strings, or `null` when empty.

## pack

`schema`, `task`, `budget`, `used_tokens`, `bytes_per_token`, `sections_indexed`, `candidates`, `items`. Optional: `dropped` (only with `--explain`; rows of `section` and `reason`).

Each item: `path`, `line`, `tier`, `tokens`, `text`, `signals`. Optional: `heading`, `pinned`. `signals` holds the ranking numbers: `score`, `bm25`, `path_score`, and optional `bm25_rank`, `path_rank`, `fresh_rank`. Treat `signals` as diagnostics, not as a contract on the values.

## lint

`schema`, `ok`, `findings`, `files_scanned`.

## canary list

`schema`, `ok`, `canaries`.

## adapters

`adapters status`: `schema` (string), `ok`, `entries`, `shadowing`. `adapters list`: `schema`, `ok`, `adapters`. `adapters layout`: `schema`, `ok`, `layout`.

## policy digest

`schema`, `ok`, `digest`, `previous`, `changed`, `version`. `policy lint`: `schema`, `ok`, `issues`.

## mcp config

`name`, `command`, `args`, `transport`. This is the MCP client entry, so it has no `ok`.

## doctor

An array of checks: `name`, `level` (`ok`, `warn`, `fail`). Optional: `project`, `detail`.

## worktree status

An array: `path`, `branch`, `primary`, `linked`, `dirty`.

## init, link, unlink

- `init`: `ok`, `store`, `remote`.
- `link`: `ok`, `project`. The `project` object is the registry row and has no JSON tags, so its keys are capitalized: `Name`, `Path`, `Store`, `Branch`, `Remote`, `Scope`, `Guard` (with `Block` and `Words`). This is pinned as it is today and may be lowercased in a later release.
- `unlink`: `ok`, `unlinked`, `branch_kept`.

## Not covered yet

`attest`, `bench`, `up`, `upgrade`, `adopt`, `off`, `on`, `hooks`, `restore`, `worktree link` and `canary check` print JSON too. Their fields are not pinned by a test yet, so treat them as unstable.
