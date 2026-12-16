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

Seed 1, 40 notes, 100 cases per transform, 300 plain clean diffs, 100 hard negatives, guard defaults (chunk average 256, min matches 2, min percent 50).

| Transform | Recall | 95% interval |
| --- | --- | --- |
| verbatim | 96.0% | 90.2 to 98.4 |
| crlf | 99.0% | 94.5 to 99.8 |
| rename_edit | 66.0% | 56.3 to 74.5 |
| reorder | 64.0% | 54.2 to 72.7 |
| excerpt_75 | 82.0% | 73.3 to 88.3 |
| excerpt_50 | 62.0% | 52.2 to 70.9 |
| excerpt_25 | 9.0% | 4.8 to 16.2 |
| mixed | 44.0% | 34.7 to 53.8 |
| reflow | 30.0% | 21.9 to 39.6 |
| whitespace | 25.0% | 17.5 to 34.3 |
| case_lower | 0.0% | 0.0 to 3.7 |
| comment_wrap | 0.0% | 0.0 to 3.7 |

| False positives | Count | Per 1,000 | 95% interval per 1,000 |
| --- | --- | --- | --- |
| plain clean diffs | 0 of 300 | 0.00 | 0.00 to 12.64 |
| hard negatives | 34 of 100 | 340.00 | 254.61 to 437.22 |

Scanning one diff took a median of 13 microseconds and p95 of 26 on the machine that produced these numbers.

Sweep excerpt at min percent 50 (mean recall is the unweighted mean over the twelve transforms; hard is per 1,000 hard negatives):

| Chunk average | Min matches | Mean recall | Hard per 1,000 |
| --- | --- | --- | --- |
| 128 | 2 | 75.7% | 340 |
| 256 | 1 | 64.8% | 340 |
| 256 | 2 (default) | 48.1% | 340 |
| 256 | 3 | 32.9% | 330 |
| 512 | 3 | 9.8% | 30 |

Smaller chunks catch more edited copies at the same false positive count on plain diffs. The full grid comes from `--sweep`.

## What the numbers mean, and what they do not

- The corpus is synthetic. Real notes repeat phrases, share templates and quote public text, so real rates will differ in either direction.
- The guard hashes exact bytes. Anything that changes bytes across most of a chunk (case, comment prefixes, rewrapping, whitespace) is expected to be missed, and the table shows it. These are known limits, not bugs in the benchmark.
- Zero false positives on 300 plain diffs only bounds the rate below about 12.6 per 1,000 with 95 percent confidence.
- The hard negative rate is set by the generator: every such diff carries a passage that may live in one note, and a passage in two or more notes is dropped from the index. Read it as a worst case for that situation, not as a rate to expect.
- Paraphrase, translation and encoding (base64, URL escapes) are not simulated and are not caught by a fingerprint check.
- This is a regression gate and a way to compare settings. It is not a guarantee that any given note will be caught.
