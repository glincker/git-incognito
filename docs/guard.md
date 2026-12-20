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

## Winnowing

Besides chunks, the index holds a sample of overlapping fingerprints made by winnowing. The normalised text is cut into every 96-byte window (`k`), each is hashed, and in every run of 32 consecutive hashes (`window`) the smallest is kept. The choice does not depend on where a chunk starts, so any text shared with a note that is at least `k + window - 1` bytes long (127 bytes of normalised text, about 20 words) shares at least one fingerprint. Chunk matching alone can miss a short excerpt when its edges fall in the middle of a chunk.

Winnow tags are salted, keyed like chunk tags when the index is keyed, and count in the same thresholds as chunks. A tag found in more than one note is dropped, as for chunks. The pass version is stored in the index (`params.winnow`). An index without it reports `stale` and is rebuilt on the next `guard check`, `guard index` or hook run.

Cost: the index holds about five times as many hashes (18340 against 3412 in the benchmark corpus) and a scan takes about 45 microseconds longer per diff.

Measured with `git-incognito bench guard` (seed 1, 100 cases per transform, 300 clean and 100 hard negative diffs):

| | Before | After |
| --- | --- | --- |
| excerpt_25 recall (quarter of a passage) | 82.0% | 95.0% |
| every other transform | 99% to 100% | 100% |
| false positives, clean diffs | 0 of 300 | 0 of 300 |
| false positives, hard negatives | 34 of 100 | 35 of 100 |
| median scan per diff | 78 us | 125 us |

A hard negative carries one real passage from a single note, so a hit there is not always a false alarm. The one extra hit is a passage the new pass sees and the chunks did not.

Smaller `k` finds shorter excerpts but also matches common phrases. On this corpus `k` 32 or less flagged 60% to 97% of clean diffs, and `k` 64 flagged two lines of the repeated test text in the CLI tests as leaks, because generated prose reuses sentence frames. Text with a repeating template gives long identical runs that are real matches. Tune on your own text. A short note under `k` bytes still gets no winnow tag.

## Commands

```sh
git incognito guard install                  # pre-commit and pre-push hooks in this repo
git incognito guard check [--staged]         # scan the staged changes (default)
git incognito guard check --range base..head # scan commits, used by pre-push
git incognito guard index                    # rebuild the fingerprint index
git incognito guard block list|add|rm <glob>...
git incognito guard words list|add|rm <word>...
```

`link --guard` installs the same hooks. `sync` refreshes the index on a best-effort basis. Exit code 0 is clean, 2 is blocked. With `--json` the report has `schema`, `ok`, `mode`, `index` and `findings` (`kind`, `path`, `ref`, `detail`, and for fingerprint findings `lines`).

## Where the match is

A fingerprint finding names the changed lines that matched:

```console
guard: [fingerprint] docs/a.md: 4 of 5 chunks match private notes (lines 11-40)
```

In `--json`, `lines` is a list of `{start, end}` ranges in the changed file. The guard prints positions only, never note text, so a CI log does not repeat the leak. Ranges are approximate at the edges. A file with more added lines than `GITINCOGNITO_GUARD_EXPLAIN_MAX_LINES` gets a finding without ranges.

## Accept a known match

Some matches are fine: a public quote of a note, or an old finding you will not rewrite. Two ways to accept them.

**Baseline.** Record today's findings. Only new ones block after that. A fingerprint finding is tied to the matched text, so a different leak in the same file still blocks. A block word finding is tied to the word and the file, so baselining one line accepts that word anywhere in that file.

```console
$ git incognito guard baseline            # staged changes
$ git incognito guard baseline --range origin/main..HEAD
$ git incognito guard baseline --prune    # drop entries that no longer match
$ git incognito guard baseline --list
$ git incognito guard baseline --clear
```

A staged or pushed `.claude/settings.local.json` or `CLAUDE.local.md` (at any depth) is blocked as `local-settings-path`, exit code 2. These files record approved commands that often hold secrets. Unstage with `git rm --cached <path>`. To accept one on purpose, run `guard baseline` (inline `gi:allow` cannot apply, a path has no line).

Each finding has a stable `id`. For a fingerprint it is built from the matched tags, so moving lines in the file keeps it. The baseline lives in the state dir next to the index, never in the repo. Counts show in the report as `suppressed`. `attest` ignores the baseline, so a receipt always covers every finding. Run `guard baseline --prune` (with `--range` if the findings are in commits) to drop entries whose id is no longer among the current findings, so a fixed leak cannot hide a future match with the same id.

**Inline allow.** Put `gi:allow` and a reason on an added line:

```md
> Rotate keys after the audit. <!-- gi:allow quoted in the public changelog -->
```

That line is left out of the scan, including the block word check. A marker with no reason does nothing. Secret and canary checks in `ci check` still see the line. Each honoured marker is listed in the report as `allowed` and written to the audit log as `guard-allow`. Past `GITINCOGNITO_GUARD_ALLOW_MAX` markers in one scan, the rest are ignored.

## Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `GITINCOGNITO_GUARD_CHUNK_AVG` | 256 | Average chunk size in bytes. |
| `GITINCOGNITO_GUARD_CHUNK_MIN` | 64 | Minimum chunk size. |
| `GITINCOGNITO_GUARD_CHUNK_MAX` | 1024 | Maximum chunk size. |
| `GITINCOGNITO_GUARD_CHUNK_AVG2` | 96 | Average size of a second, smaller chunk pass that catches short excerpts. 0 turns it off, values below 96 are raised to 96. |
| `GITINCOGNITO_GUARD_WINNOW_K` | 96 | Winnowing k-gram length in bytes of normalised text. |
| `GITINCOGNITO_GUARD_WINNOW_WINDOW` | 32 | Winnowing window in k-grams. 0 turns the pass off. |
| `GITINCOGNITO_GUARD_NORMALIZE` | 1 | Set to 0 to fingerprint raw bytes instead of normalised text. |
| `GITINCOGNITO_GUARD_SKIP_BELOW` | 48 | Added text shorter than this many bytes is not fingerprinted. |
| `GITINCOGNITO_GUARD_MAX_FILE_KB` | 1024 | Larger note files are not indexed. |
| `GITINCOGNITO_GUARD_MIN_MATCHES` | 2 | Minimum matching chunks to count as a leak. |
| `GITINCOGNITO_GUARD_MIN_PERCENT` | 50 | Minimum share of matching chunks to count as a leak. |
| `GITINCOGNITO_GUARD_EXPLAIN_MAX_LINES` | 4000 | Added lines per file searched for matching ranges. |
| `GITINCOGNITO_GUARD_ALLOW_MAX` | 20 | Inline allow markers honoured per scan. |
| `GITINCOGNITO_GUARD_ALLOW_MISSING` | 0 | Set to 1 to let a hook pass when the binary cannot be found. |

Chunk settings are stored in the index, so a check always chunks the way the index was built. The index also carries a version: an index from an older release is rebuilt on the next refresh without any action.

## Safety notes

- The hooks fail closed: if the binary is missing the commit or push is refused unless you set the variable above.
- The index holds hashes only and cannot be turned back into note text.
- Hooks are local and `--no-verify` skips them. Treat the guard as a safety net, not access control.
- `guard install` keeps existing hook content and replaces only its own block.

## Limits

- It does not detect secret formats (keys, tokens). Keep those out of notes.
- Normalisation makes the guard blind to formatting, so two texts that differ only in punctuation or case look the same. Paraphrase and translation are still not caught, and a reworded text that keeps no run of about 20 identical words is missed by winnowing too.
- Very short notes are not fingerprinted (see below).
- Windows is beta: the short test suite passes there in CI.

## Very short notes

A note of a line or two is not guarded. Text chunks shorter than `GITINCOGNITO_GUARD_SKIP_BELOW` (48 bytes by default) get no fingerprint, so a pasted copy passes the check.

To see which notes are affected:

- `git incognito guard index` prints how many notes and fingerprints it built, then lists every note with zero fingerprints. It prints paths only. With `--json` the same lists are in `notes` and `skipped`.
- `git incognito doctor` shows a `guard-coverage` warning for the same notes.

You can lower the threshold, for example `GITINCOGNITO_GUARD_SKIP_BELOW=16`. The trade-off is more false positives, because short common phrases in your notes will then match ordinary project text. Rebuild the index after changing it. Longer notes of a few paragraphs are caught without any change.
