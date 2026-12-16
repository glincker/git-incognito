# Leak guard

The guard keeps private notes out of commits and public remotes. It runs as git hooks, and you can also call it yourself.

## What it checks

1. **Paths.** Anything under `.incognito/`, the managed link targets (such as `CLAUDE.local.md`) and every glob you add with `guard block`.
2. **Block words.** Words you add with `guard words`, matched case-insensitively in added lines and in commit messages.
3. **Content fingerprints.** Your notes are first normalised (lower case, one space between words, no punctuation, comment markers, bullets, list numbers, zero-width characters, and one Unicode form for accents, quotes, dashes and spaces, see Normalisation below), then cut into content-defined chunks and reduced to 64-bit hashes (an index kept under `~/.incognito`, never the text). Added text that shares enough chunks with a note is blocked, even after a rename, a light edit, a change of case, rewrapping, a comment prefix or a short excerpt.


## Normalisation

Text is normalised before it is fingerprinted, for notes and for scanned input alike. The current version is 2 and is stored in the index (`params.norm`). An index built with another version reports `stale` and is rebuilt by the next `guard check`, `guard index` or hook run, so old and new tags are never mixed.

Rules, in order:

1. Decode. A UTF-8 BOM is dropped. UTF-16 with a BOM (either byte order) is decoded to UTF-8. UTF-16 without a BOM is decoded only when the bytes are mostly ASCII text in one byte order and decode without NUL bytes. Other data with NUL bytes is still treated as binary and skipped.
2. Unicode NFKC. Precomposed and decomposed accents agree, and compatibility forms fold (ligatures such as the single "fi" character, superscripts, fullwidth letters, no-break and typographic spaces).
3. Dropped: zero-width characters, the soft hyphen, bidi controls (LRM, RLM, embeddings, isolates, ALM) and variation selectors.
4. Mapped: dash and minus variants to `-`, curly quotes to straight quotes, CR, NEL, line and paragraph separators to a newline.
5. Lower case. Letters, digits, underscore and combining marks make words. Everything else separates words. A list number at the start of a line is dropped.

The result is stable: normalising it again changes nothing. A fuzz test checks that, and that the output is valid UTF-8, for any input.

Not covered: look-alike letters from other scripts (a Cyrillic `ѕ` for a Latin `s`) stay different words, and so do accents against no accents. UTF-16 without a BOM and with mostly non-Latin text is not detected.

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
| `GITINCOGNITO_GUARD_CHUNK_AVG` | 256 | Average chunk size in bytes. |
| `GITINCOGNITO_GUARD_CHUNK_MIN` | 64 | Minimum chunk size. |
| `GITINCOGNITO_GUARD_CHUNK_MAX` | 1024 | Maximum chunk size. |
| `GITINCOGNITO_GUARD_CHUNK_AVG2` | 96 | Average size of a second, smaller chunk pass that catches short excerpts. 0 turns it off, values below 96 are raised to 96. |
| `GITINCOGNITO_GUARD_NORMALIZE` | 1 | Set to 0 to fingerprint raw bytes instead of normalised text. |
| `GITINCOGNITO_GUARD_SKIP_BELOW` | 48 | Added text shorter than this many bytes is not fingerprinted. |
| `GITINCOGNITO_GUARD_MAX_FILE_KB` | 1024 | Larger note files are not indexed. |
| `GITINCOGNITO_GUARD_MIN_MATCHES` | 2 | Minimum matching chunks to count as a leak. |
| `GITINCOGNITO_GUARD_MIN_PERCENT` | 50 | Minimum share of matching chunks to count as a leak. |
| `GITINCOGNITO_GUARD_ALLOW_MISSING` | 0 | Set to 1 to let a hook pass when the binary cannot be found. |

Chunk settings are stored in the index, so a check always chunks the way the index was built. The index also carries a version: an index from an older release is rebuilt on the next refresh without any action.

## Safety notes

- The hooks fail closed: if the binary is missing the commit or push is refused unless you set the variable above.
- The index holds hashes only and cannot be turned back into note text.
- Hooks are local and `--no-verify` skips them. Treat the guard as a safety net, not access control.
- `guard install` keeps existing hook content and replaces only its own block.

## Limits

- It does not detect secret formats (keys, tokens). Keep those out of notes.
- Normalisation makes the guard blind to formatting, so two texts that differ only in punctuation or case look the same. Paraphrase and translation are still not caught.
- Very short notes are not fingerprinted (see below).
- Windows is untested.

## Very short notes

A note of a line or two is not guarded. Text chunks shorter than `GITINCOGNITO_GUARD_SKIP_BELOW` (48 bytes by default) get no fingerprint, so a pasted copy passes the check.

To see which notes are affected:

- `git incognito guard index` prints how many notes and fingerprints it built, then lists every note with zero fingerprints. It prints paths only. With `--json` the same lists are in `notes` and `skipped`.
- `git incognito doctor` shows a `guard-coverage` warning for the same notes.

You can lower the threshold, for example `GITINCOGNITO_GUARD_SKIP_BELOW=16`. The trade-off is more false positives, because short common phrases in your notes will then match ordinary project text. Rebuild the index after changing it. Longer notes of a few paragraphs are caught without any change.
