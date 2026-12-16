# Leak guard

The guard stops private notes from reaching a commit or a public remote. It runs as git hooks and as a command you can call yourself.

## What it checks

1. **Paths.** Anything under `.incognito/`, the managed link targets (such as `CLAUDE.local.md`) and every glob you add with `guard block`.
2. **Block words.** Words you add with `guard words`, matched case-insensitively in added lines and in commit messages.
3. **Content fingerprints.** Your notes are cut into content-defined chunks and reduced to 64-bit hashes (an index kept under `~/.incognito`, never the text). Added text that shares enough chunks with a note is blocked, even after a rename or a light edit.

## Commands

```sh
git incognito guard install                  # pre-commit and pre-push hooks in this repo
git incognito guard check [--staged]         # scan the staged changes (default)
git incognito guard check --range base..head # scan commits, used by pre-push
git incognito guard index                    # rebuild the fingerprint index
git incognito guard block list|add|rm <glob>...
git incognito guard words list|add|rm <word>...
```

`link --guard` installs the same hooks. `sync` refreshes the index on a best-effort basis. Exit code 0 is clean, 2 is blocked. With `--json` the report has `schema`, `ok`, `mode`, `index` and `findings` (`kind`, `path`, `ref`, `detail`).

## Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `GITINCOGNITOR_GUARD_CHUNK_AVG` | 256 | Average chunk size in bytes. |
| `GITINCOGNITOR_GUARD_CHUNK_MIN` | 64 | Minimum chunk size. |
| `GITINCOGNITOR_GUARD_CHUNK_MAX` | 1024 | Maximum chunk size. |
| `GITINCOGNITOR_GUARD_SKIP_BELOW` | 48 | Added text shorter than this many bytes is not fingerprinted. |
| `GITINCOGNITOR_GUARD_MAX_FILE_KB` | 1024 | Larger note files are not indexed. |
| `GITINCOGNITOR_GUARD_MIN_MATCHES` | 2 | Minimum matching chunks to count as a leak. |
| `GITINCOGNITOR_GUARD_MIN_PERCENT` | 50 | Minimum share of matching chunks to count as a leak. |
| `GITINCOGNITOR_GUARD_ALLOW_MISSING` | 0 | Set to 1 to let a hook pass when the binary cannot be found. |

Chunk settings are stored in the index, so a check always chunks the way the index was built.

## Safety notes

- The hooks fail closed: if the binary is missing the commit or push is refused unless you set the variable above.
- The index holds hashes only and cannot be turned back into note text.
- Hooks are local. Anyone can skip them with `--no-verify`, so treat the guard as a safety net, not access control.
- `guard install` keeps existing hook content and replaces only its own block.

## Limits

- It does not detect secret formats (keys, tokens). Keep those out of notes.
- Very short snippets are skipped on purpose, see `SKIP_BELOW`.
- Windows is untested.
