# Audit log

A tamper-evident record of what agents read and wrote in your private notes. Each line carries the SHA-256 of the line before it, so editing, deleting or reordering a line breaks the chain.

## What it records

One JSON line per event:

```json
{"time":"2026-12-16T17:14:15Z","actor":"claude","action":"read","path":".incognito/plan.md","bytes":12,"prev":"000...000"}
```

- `time`: UTC.
- `actor`: an agent name or `cli`.
- `action`: `read`, `write`, `guard-block` or `airlock-redact`.
- `path`: relative to the project.
- `bytes`: size of the file, or of the written content.
- `prev`: SHA-256 of the previous line (64 zeros for the first).

## What it does not record

File contents, prompts, tool output or secrets. Only paths and byte counts. Shell commands that read a file (`cat`, `grep`) are not seen, only the tool calls a hook reports.

## Where it lives

`$GITINCOGNITO_HOME/state/<project>.audit.jsonl` (default `~/.incognito`), mode 0600. Appends take a file lock, so parallel agents do not corrupt it. The chain is a plain SHA-256 chain, not keyed.

## Commands

```sh
git incognito audit log [--since 24h] [--actor X] [--json]
git incognito audit verify [--anchor <hash>] [--json]
git incognito audit export --format csv|json [--since 7d] [--actor X]
git incognito audit record --actor X --action read --path P [--bytes N]
```

`record` is silent on success and takes about as long as a file append. A path outside the project is refused.

```text
$ git incognito audit log
2026-12-16T17:14:15Z  claude     read           .incognito/plan.md (12 bytes)
2026-12-16T17:14:15Z  cli        write          .incognito/plan.md (12 bytes)
$ git incognito audit verify
ok: 2 records, head 3d8c4ba6785ddefc822bbdaaa2293a6e35102a1f0727c366f798e3410eb3d4d0
```

After someone edits the first line (`claude` to `mallory`):

```text
$ git incognito audit verify
tampered: line 2: prev does not match the hash of the line before it (edited, removed or reordered)
$ echo $?
1
```

The report names the first line whose link is broken. That is the line after the edit, since the edited line no longer hashes to what it stored.

## Hook for Claude Code

Off by default. To log reads, writes and edits of private notes:

```sh
git incognito adapters apply --audit-hook [--settings <file>] [--dry-run]
```

This adds one `PostToolUse` entry (matcher `Read|Write|Edit`) to `.claude/settings.local.json` in the project, running `audit record --hook --actor claude`. It never edits global settings, is idempotent and keeps a `.bak` of the old file. The hook logs only files inside `.incognito` (links into it count) and never fails the tool call.

## Honest limits

- Someone with write access to the log can rebuild the whole chain from the first line and `verify` will pass. A chain proves order and integrity, not authorship.
- Cutting lines from the end also passes `verify`. Both gaps close if you save the head hash somewhere the attacker cannot write (a ticket, a signed message, another machine) and check it later:

```sh
git incognito audit verify --json       # note "head"
git incognito audit verify --anchor 3d8c4ba6...   # fails if the log no longer ends there
```

- Anchor after every period you care about. Records added after the anchor make the head differ, so verify against an anchor means "the log at that moment was this".
- Only hooked tool calls are logged. An agent that reads files through a shell command is not seen.
