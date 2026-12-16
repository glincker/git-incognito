# Context packs

`git incognito pack` assembles the smallest relevant slice of your private notes for a task, under a token budget. Agents get the few sections that matter instead of the whole notes folder or a list of substring hits.

## Commands

```sh
git incognito pack "fix the invoice retry bug" [--budget 4000] [--explain] [--format md|json] [--json]
git incognito pack from-diff [--range base..head | --staged] [--budget N] [--explain]
git incognito pack eval --fixtures <dir> [--budget N]
```

- The pack body goes to stdout. `--explain` prints, on stderr, why each section was chosen (scores and signals) and what was dropped.
- `from-diff` builds the task text from the branch name, the changed files and the symbols declared in the added lines. Without a flag it uses the staged changes, or the working tree when nothing is staged.
- `eval` reads `<dir>/notes/` and `<dir>/queries.json` (a list of `{"task", "expect": ["path.md"]}`), then reports recall at k and the token cost against all notes. A small synthetic set lives in `internal/pack/testdata/eval`.

## How ranking works

1. Notes (`.md`, `.markdown`, `.txt`) are split into sections by heading path. Nothing is stored: the index is built in memory on every run.
2. Three signals rank the sections: BM25 over the section text, BM25 over the path and heading, and freshness from the latest commit time of each note in the notes worktree (file time when it is not a git worktree).
3. The signal rankings are combined with reciprocal rank fusion, so no score scaling is needed. Weights are env vars.
4. Near duplicate sections (word shingle overlap above a threshold) are collapsed, keeping the higher ranked one.
5. Packing is tiered and never exceeds the budget: pinned notes first (front matter `priority: 1`, or a file under a pinned folder, default `rules/`, capped to a share of the budget), then ranked sections in full, then summaries (heading plus first lines), then one line pointers (`path#heading`). A section shrinks before it is dropped.

Tokens are approximated as bytes divided by `GITINCOGNITO_PACK_BYTES_PER_TOKEN` (default 4), rounded up, over the exact text returned.

## Safety

Notes with `private: never` in the front matter are skipped. Lines that look like canary markers are removed before indexing. Only the notes folder is read: symlinks (files or folders) are refused, git internals are skipped, and files over the size limit or with binary content are ignored.

## MCP

The server adds two read-only tools in every mode: `context_pack` (task, budget, optional explain) and `notes_related` (notes similar to, or linking to, one note). Output is bounded by the pack budget ceiling and the existing result cap.

## Limits

Ranking is lexical. It matches words, not meaning, so a task phrased with different vocabulary than the notes can miss them. There is no guarantee a needed section is included, only that the pack fits the budget. Token counts are approximate. Eval numbers on a small synthetic set say little about your own notes.

## Environment variables

All names start with `GITINCOGNITO_PACK_`. Defaults in brackets.

| Suffix | Meaning |
| --- | --- |
| `BYTES_PER_TOKEN` | Token approximation [4] |
| `BUDGET`, `MAX_BUDGET` | Default budget [4000] and ceiling [16000] |
| `MAX_TASK_BYTES` | Longest task text [4096] |
| `MAX_FILES`, `MAX_FILE_BYTES` | Scan limits [5000, 262144] |
| `RRF_K` | Fusion constant [60] |
| `WEIGHT_BM25`, `WEIGHT_PATH`, `WEIGHT_FRESH` | Signal weights [1, 0.5, 0.2] |
| `DEDUP_JACCARD`, `SHINGLE` | Duplicate threshold and shingle size [0.8, 3] |
| `SUMMARY_LINES`, `SUMMARY_BYTES` | Summary tier size [3, 400] |
| `PIN_SHARE`, `PIN_DIRS` | Pinned budget share [0.4] and folders [rules/] |
| `MAX_CANDIDATES` | Ranked sections considered [60] |
| `CANARY_PATTERN` | Regexp for lines never packed |
| `GIT_LOG_COMMITS` | Commits read for freshness [500] |
| `EVAL_K`, `EXPLAIN_MAX` | Eval k [5] and listed drops [40] |
