# JSON output

Add `--json` to a command and it prints one JSON document on stdout. Scripts, the Go package ([sdk.md](sdk.md)) and the Node wrapper read this output, so the field names listed here are pinned by a test (`internal/cli/json_golden_test.go`). A rename or removal fails CI.

This page was written from the code, command by command. Commands that are not listed print `ok` plus a few fields; run them with `--json` to see them.

## Rules

- Exit codes are listed in the table below. They are constants in `internal/cli/exitcodes.go` (`ExitOK`, `ExitError`, `ExitUnsafe`) and a test pins their values.
- Success output has a top level `ok: true` for commands that print an object. Commands that list rows (`status`, `sync`, `pull`, `doctor`, `worktree status`) print a JSON array and have no top level `ok`.
- Any failure prints this envelope on stdout (and nothing on stderr) in `--json` mode:

  ```json
  {"code":1,"error":"<path> is not linked, run: git incognito link","ok":false}
  ```

- New fields may be added in any release. Existing fields keep their name and type. Fields marked "optional" are left out when empty (`omitempty`).
- Reports that carry `schema` use an integer (`guard check`, `guard scan`, `pack`, `lint`, `canary`, `policy`) or a string (`adapters`, `attest`). The number changes only when a field is removed or its meaning changes.
- Output never contains the text of a private note, except `pack`, whose job is to return note sections.

## Exit codes

| Code | Name | Meaning |
| --- | --- | --- |
| 0 | `ExitOK` | Done, nothing wrong found. |
| 1 | `ExitError` | The command failed: bad usage, unknown command, missing store or project, a git or I/O error. `audit` and `policy lint` also use 1 when their report holds errors. |
| 2 | `ExitUnsafe` | The tool stopped on purpose and needs a human: a leak or secret was found (`guard`, `canary`, `lint`, `attest`), an open merge conflict, or a state it will not touch (symlinks, unsynced notes, a tracked pointer, a package manager install). The report is still printed. |

Environment variables are listed in [env.md](env.md).

## version

`version`, `commit`, `date`, `go_version` (all strings).

## status

An array, one row per project. `name`, `path`, `linked`, `dirty`, `ahead`, `behind`, `diverged`. Optional: `hidden`, `merging`, `conflicts` (array of paths), `last_sync` (RFC 3339), `error`.

## sync, pull

An array, one row per project: `name`, `committed`, `pushed`. Optional: `pulled` (`up-to-date`, `fast-forward`, `merged`, `conflict`, `no-remote`), `skipped`, `error`, `ahead`, `behind`, `conflicts`, `copies`, `kept`, `dry_run` (pull only).

## guard check

`schema`, `ok`, `mode` (`staged`, `range` or `stdin`), `index` (`none`, `fresh`, `rebuilt`), `findings`.

Each finding: `kind` (`notes-path`, `blocked-path`, `managed-path`, `fingerprint`, `block-word`), `detail`. Optional: `id` (stable finding id), `path`, `ref` (commit, or the text kind for stdin), `lines` (fingerprint findings: array of `{start, end}` ranges in the changed file). A finding never echoes a block word or note text.

`guard check` also prints `suppressed` (findings hidden by the baseline) and `allowed` (honoured inline allow markers, each `path`, `line`, `reason`) when they are not empty.

Exit code 2 when `ok` is false, and the report is still printed.

## guard baseline

`schema`, `ok`, `added`, `removed`, `total`. Optional: `entries` (with `--list`: each `id`, `kind`, optional `path`).

## scan

`schema`, `ok`, `root`, `in_git`, `mode`, `findings`, `files_scanned`, `next_steps`. Each finding adds `source`, `tracked` and `pushed` to the `guard scan` fields. Optional: `revisions_scanned`, `truncated`.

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

## attest

`attest create`: `schema`, `ok`, `head`, `commits`, `files`, `chunks`, `notes_ref`, `file`. `attest verify`: `schema`, `status`, `ok`, `reason`. Optional: `head`, `signer`, `fingerprint`, `commits`, `added`. `attest publish`: `schema`, `ok`, `remote`, `ref`. Verify exits 2 when the status is not `ok`.

## bench

`bench guard` prints the report: `schema`, `config`, `params`, `min_matches`, `min_percent`, `index_chunks`, `transforms` (rows of `name`, `n`, `hits`, `rate`, `lo`, `hi`), `clean`, `hard`, `latency`. With `--check-baseline` it prints `ok`, `regressions` and `report` (the same report). Exit code 2 when there is a regression. The numbers are measurements, so only the field names are pinned.

## up

`schema`, `ok`, `dry_run`, `project`, `digest`, `steps`. Each step: `name`, `action` (`todo`, `done`, `ok`, `skip`). Optional: `detail`.

## upgrade

`current`, `latest`, `update_available`, `upgraded` (all pinned). An install that a package manager owns is refused with exit code 2 and the error envelope plus `manager` (Node installs).

## adopt

`ok`, `adopted` (the folder moved), `ignored` (top level entries left in place, an array or `null`).

`adopt --tools`: `schema` (`git-incognito/adopt-tools/v1`), `ok`, `dry_run`, `adopted` (items moved), `items` (`tool`, `path`, `dest`, `status` of `move`, `tracked`, `linked`, `conflict` or `refused`, optional `reason`), `next` (adapter commands to run). Exit code 2 on any `conflict` or `refused`.

## off, on

`ok`, `hidden`, `project`. `off` adds `removed` and `kept`. `on` adds `restored`. When the project is already in that state, `already: true` replaces the lists. If `on` refuses because a file changed, the report is `ok: false`, `code: 2` and `items`, with exit code 2.

## editor vscode

`ok`, `schema` (1), `target` (`workspace` or `user`), `path`, `action` (`create`, `add`, `none` or `refused`), `applied`, `already`, `snippet`. Optional: `exclude` (lines it would add to `.git/info/exclude`), `backup` (copy of the old file), `reason` and `code` (set when refused, exit code 2). A plan has `applied: false`.

## hooks install

`ok`, `actions`: one line per thing it did or found.

## restore

An array, one row per project: `name`, `status`.

## worktree link

An array, one row per worktree: `worktree`, `layer`, `state`. Exit code 2 when a state starts with `conflict`.

## canary check

`schema`, `ok`, `mode` (`staged`, `range`, `stdin`, `paths`), `hits`. Each hit: `token`, `source`, `file`. Exit code 2 when there is a hit; the report is still printed. A hit never echoes the surrounding text.

## Golden files

The key paths of every command above are stored in `internal/cli/testdata/golden/*.keys`. After a deliberate change, run `go test ./internal/cli -run Golden -update-golden`, review the diff, and update this page and the changelog in the same commit.
