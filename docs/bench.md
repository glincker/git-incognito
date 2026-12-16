# Guard benchmark

`git incognito bench guard` measures how well the content fingerprint check of the [leak guard](guard.md) catches private text that was copied, edited or reshaped. It runs the real guard code on a generated corpus, so the numbers move when the guard changes.

## Method

1. A seeded generator writes synthetic notes (made-up words in prose, bullet lists and code-like lines) and builds a fingerprint index from them with the guard's own `Build`.
2. For each transform, it takes a passage of about 1,800 bytes from a random note, applies the transform, and inserts the result into an unrelated generated diff of one to three files. One diff is one case.
3. The guard's `Scanner.Added` scans each case. A case counts as caught when it reports a fingerprint finding.
4. Recall per transform is caught cases over leak cases, with a Wilson 95 percent interval. False positives are counted on two kinds of clean diff: plain ones, and hard negatives that also carry one shared passage which may live in exactly one note.

Transforms: verbatim copy, CRLF line endings, two identifiers renamed plus about 2 percent of words replaced, prose reflowed to another width, whitespace changes, about 10 percent of neighbouring lines swapped, a contiguous 25, 50 or 75 percent excerpt, lower casing, every line wrapped as a comment, and private paragraphs mixed with unrelated ones.

## Reproduce

```sh
git incognito bench guard --seed 1                  # table on stdout
git incognito bench guard --seed 1 --sweep --json   # add the parameter sweep
git incognito bench guard --out report.json         # keep the full JSON report
git incognito bench guard --check-baseline docs/bench-baseline.json   # CI gate
git incognito bench guard --write-baseline docs/bench-baseline.json   # refresh it
```

The same seed gives the same corpus and the same recall numbers. Only the latency fields depend on the machine. The gate regenerates the corpus from the settings stored in the baseline, then exits 2 when any transform loses more than `GITINCOGNITO_BENCH_TOL_RECALL` points (default 2) or false positives rise by more than `GITINCOGNITO_BENCH_TOL_FP` per 1,000 (default 1). Corpus size is set with `GITINCOGNITO_BENCH_NOTES`, `_CASES`, `_CLEAN`, `_HARD`, `_NOTE_BYTES`, `_UNIT_BYTES`, `_EDIT_PCT` and `_REORDER_PCT`. The guard settings come from the usual `GITINCOGNITO_GUARD_*` variables.

## Results

Seed 1, 40 notes, 100 cases per transform, 300 plain clean diffs, 100 hard negatives, guard defaults (chunk average 256, second pass average 96, min matches 2, min percent 50, text normalised). "Before" is the same run with `GITINCOGNITO_GUARD_NORMALIZE=0` and `GITINCOGNITO_GUARD_CHUNK_AVG2=0`.

| Transform | Before | After | After, 95% interval |
| --- | --- | --- | --- |
| verbatim | 96.0% | 100.0% | 96.3 to 100.0 |
| crlf | 99.0% | 100.0% | 96.3 to 100.0 |
| rename_edit | 66.0% | 100.0% | 96.3 to 100.0 |
| reorder | 64.0% | 99.0% | 94.5 to 99.8 |
| excerpt_75 | 82.0% | 100.0% | 96.3 to 100.0 |
| excerpt_50 | 62.0% | 99.0% | 94.5 to 99.8 |
| excerpt_25 | 9.0% | 82.0% | 73.3 to 88.3 |
| mixed | 44.0% | 100.0% | 96.3 to 100.0 |
| reflow | 30.0% | 100.0% | 96.3 to 100.0 |
| whitespace | 25.0% | 100.0% | 96.3 to 100.0 |
| case_lower | 0.0% | 100.0% | 96.3 to 100.0 |
| comment_wrap | 0.0% | 100.0% | 96.3 to 100.0 |

| False positives | Before | After | Per 1,000 after | 95% interval per 1,000 |
| --- | --- | --- | --- | --- |
| plain clean diffs | 0 of 300 | 0 of 300 | 0.00 | 0.00 to 12.64 |
| hard negatives | 34 of 100 | 34 of 100 | 340.00 | 254.61 to 437.22 |

With 3,000 plain clean diffs (`GITINCOGNITO_BENCH_CLEAN=3000`, seeds 1 and 3) there were 0 false positives, which bounds the rate below 1.3 per 1,000. On seed 7 the hard negative count rose from 37 to 46 of 100: those diffs carry a passage that really lives in one note, and the guard now finds it more often.

Scanning one diff took a median of 55 microseconds and p95 of 97 on the machine that produced these numbers (before: 14 and 26). The cost is normalisation plus a second chunk pass.

Sweep excerpt at min percent 50 (mean recall is the unweighted mean over the twelve transforms; hard is per 1,000 hard negatives):

| Chunk average | Min matches | Mean recall | Hard per 1,000 |
| --- | --- | --- | --- |
| 128 | 2 | 99.4% | 340 |
| 256 | 1 | 99.6% | 430 |
| 256 | 2 (default) | 98.3% | 340 |
| 256 | 3 | 96.4% | 310 |
| 512 | 3 | 95.6% | 310 |

Normalisation alone (second pass off) lifted reflow, whitespace, case and comment wrapping to 90 to 95 percent; the second, smaller chunk pass took the rest, mostly excerpts and edited copies. The full grid comes from `--sweep`.

## What the numbers mean, and what they do not

- The corpus is synthetic. Real notes repeat phrases, share templates and quote public text, so real rates will differ in either direction.
- The guard hashes normalised words. Case, comment prefixes, rewrapping and whitespace no longer change the fingerprint, but renaming most words, translating or paraphrasing still does.
- Recall near 100 percent comes from a generator whose transforms are the ones the guard was tuned on. Real edits are messier, so expect lower numbers.
- Zero false positives on 300 plain diffs only bounds the rate below about 12.6 per 1,000 with 95 percent confidence.
- The hard negative rate is set by the generator: every such diff carries a passage that may live in one note, and a passage in two or more notes is dropped from the index. Read it as a worst case for that situation, not as a rate to expect.
- Paraphrase, translation and encoding (base64, URL escapes) are not simulated and are not caught by a fingerprint check.
- This is a regression gate and a way to compare settings. It is not a guarantee that any given note will be caught.
