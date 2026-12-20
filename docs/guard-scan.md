# Scan agent files for secrets

`git incognito guard scan` finds credentials in the files AI coding tools leave
in your project. It reads files and git history. It writes nothing and sends
nothing anywhere.

## First look at any repo

Run `git incognito scan` in any repo. It needs no link and no setup. It reads
agent files on disk and their git history, and writes nothing.

    git incognito scan            # current repo
    git incognito scan ~/work/app --json

Each finding shows the file, line, kind, a redacted preview, whether the file
is tracked, and whether it is already on a remote. A pushed secret needs
rotating first. The last lines print next steps: rotate, `git incognito link`,
`git incognito adapters apply`.

Exit codes: 0 clean, 1 error, 2 secrets found. JSON carries `"schema": 1`,
`in_git`, `next_steps`, and per finding `source` (`working-tree` or
`history`), `tracked` and `pushed`. History depth follows
`GITINCOGNITO_SCAN_HISTORY_COMMITS`. A folder that is not a git repo is scanned
on disk only. The rest of this page covers `guard scan`, which has more flags.

## Why

Clicking "don't ask again" can store a token inside an agent allow rule. Those
files then get committed or stay in history. Rules files like `CLAUDE.md` have
the same risk when someone pastes a key into them.

## Run it

    git incognito guard scan                  # agent files on disk
    git incognito guard scan --history        # also every past revision
    git incognito guard scan --staged         # only what you staged
    git incognito guard scan --paths docs,x.md --json

Exit codes: 0 clean, 2 secrets found, 1 error. Warnings alone exit 0.
JSON output carries `"schema": 1`.

## Where it looks

`.claude/**`, `.cursor/**`, `.cursorrules`, `.codex/**`, `.agents/**`,
`.windsurf/**`, `.windsurfrules`, `.continue/**`, `.roo/**`, `.clinerules`,
`GEMINI.md`, `CLAUDE.md`, `CLAUDE.local.md`, `AGENTS.md`,
`AGENTS.override.md`, `.mcp.json`, `.github/copilot-instructions.md` and the
`.incognito/` notes folder. Ignored files are read too, because local settings
usually live there. Symlinks are never followed.

## What it finds

| Kind | Examples |
| --- | --- |
| Token formats | GitHub, GitLab, npm, AWS key ids, Slack, Stripe, Google, OpenAI style and `sk-ant-` style keys, JWTs, private key blocks |
| Command secrets | `Authorization: Basic` or `Bearer` values, passwords in URLs, `sshpass -p` |
| Entropy | A long random-looking string on a line that mentions a token, key or password |
| Structure | In `.claude/settings*.json`: allow rules that embed a secret (error), or that are too broad, such as bare `Bash` or `curl`, `ssh`, `scp`, `wget` wildcards (warning) |

`--history` reads the lines each commit added. A secret is reported at the
commit that introduced it, even when HEAD is clean.

## Reading a finding

Each finding has a kind, path, line, severity, fix and (for history) commit.
The preview shows the first 4 characters and the length, like
`ghp_**** (40 chars)`. Short secrets show fewer. The full value is never printed.

## Fixing one

1. Rotate the credential. Treat it as exposed.
2. Stop tracking the file: `git rm --cached <path>`.
3. Keep it local: `git incognito adopt <path>`.
4. For history hits, purge the revision (for example with `git filter-repo`)
   before sharing the repo.

## Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `GITINCOGNITO_SCAN_MAX_FILE_KB` | 512 | Skip larger files |
| `GITINCOGNITO_SCAN_MAX_FILES` | 2000 | File limit per scan |
| `GITINCOGNITO_SCAN_ENTROPY_MIN` | 4.3 | Entropy bits per character to flag |
| `GITINCOGNITO_SCAN_ENTROPY_LEN` | 32 | Shortest string the entropy check reads |
| `GITINCOGNITO_SCAN_HISTORY_COMMITS` | 2000 | Commits read by `--history` |
| `GITINCOGNITO_SCAN_HISTORY_MAX_MB` | 64 | Diff text read by `--history` |
| `GITINCOGNITO_SCAN_DOCTOR` | off | `1` adds a warning-only step to `doctor` |

## Limits

- It matches patterns. A secret in an unknown format, split across lines or
  encoded can be missed. A clean result is not proof.
- The entropy check needs a nearby keyword, so some tokens slip through.
- Only the listed agent files are scanned. Use `--paths` for others.
- History covers added lines within the limits above.
