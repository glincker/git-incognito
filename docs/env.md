# Environment variables

Every `GITINCOGNITO_` variable the code reads is listed here. A test (`TestEnvVarsAreDocumented` in `internal/cli/json_golden_test.go`) scans the Go sources and fails when a variable is read but missing from this page, or listed here but no longer read. Add a row when you add a variable.

## How values are read

- Numbers that are missing, not numbers or out of range fall back to the default. They are never an error.
- The old `GITINCOGNITOR_` spelling still works for every variable below, except `GITINCOGNITO_GIT_TIMEOUT_SECS` and `GITINCOGNITO_GIT_MAX_RECORD_BYTES`, which only accept the new name. The new name wins when both are set.
- A policy file can set some of the guard limits. A variable you export always wins over the policy value.
- Outside this list the tool also reads `XDG_CONFIG_HOME` (where the age key lives, see [spaces.md](spaces.md)) and the usual home directory.

## State and git

| Variable | Default | What it does |
| --- | --- | --- |
| `GITINCOGNITO_HOME` | `~/.incognito` | Folder for the store, registry and state. |
| `GITINCOGNITO_VSCODE_USER_SETTINGS` | the VS Code user settings path | File that `editor vscode --user` edits. |
| `GITINCOGNITO_GIT_TIMEOUT_SECS` | 120 | Time limit for one git call. 0 turns the limit off. |
| `GITINCOGNITO_GIT_MAX_RECORD_BYTES` | 16 MiB | Largest single record read from a streamed git command. |
| `GITINCOGNITO_SKIP_PRIVATE_CHECK` | unset | Set to `1` to skip the check that the notes remote is private. The check covers GitHub (through `gh`), and gitlab.com, codeberg.org and bitbucket.org (one anonymous request that must not answer 200). |
| `GITINCOGNITO_REMOTE_HOSTS` | unset | Comma list of `host=kind` for self-hosted notes remotes, kind `gitlab`, `gitea` (Gitea and Forgejo) or `bitbucket`. Example: `git.example.org=gitlab,forge.example.org=gitea`. Hosts are names only, no port. Bad entries are ignored. |
| `GITINCOGNITO_REMOTE_CHECK_TIMEOUT_MS` | 4000 | Time limit in milliseconds for the anonymous public-remote request. |
| `GITINCOGNITO_TIMER_SECS` | 900 | Interval of the launchd timer written by `hooks install --launchd`. |

## Sync

| Variable | Default | What it does |
| --- | --- | --- |
| `GITINCOGNITO_SYNC_DEBOUNCE_SECS` | 60 | Minimum gap between two syncs of one project. 0 syncs every time. |
| `GITINCOGNITO_SYNC_PULL` | on | Set to `0`, `false`, `off` or `no` to stop `sync` from pulling first. |
| `GITINCOGNITO_SYNC_LOCK_WAIT_SECS` | 10 | How long a sync waits for another sync to finish. |
| `GITINCOGNITO_SYNC_LOCK_STALE_SECS` | 300 | Age after which a lock is treated as left over. |
| `GITINCOGNITO_SYNC_MERGE_MAX_BYTES` | 1048576 | Largest file the block merge reads. |
| `GITINCOGNITO_FAILPOINT` | unset | Test hook, older spelling of `GITINCOGNITO_CRASHPOINT` for merge steps. Do not set it. |
| `GITINCOGNITO_CRASHPOINT` | unset | Test hook: ends the process at a named crash point (`name` or `name@N`). See [testing.md](testing.md). Do not set it. |
| `GITINCOGNITO_CRASH_CHILD` | unset | Test hook: marks a crash test child process. Do not set it. |
| `GITINCOGNITO_SYNC_MERGE_MAX_BLOCKS` | 2000 | Most blocks per file in the merge. |

## Guard: fingerprint index and matching

| Variable | Default | What it does |
| --- | --- | --- |
| `GITINCOGNITO_GUARD_CHUNK_AVG` | 256 | Average chunk size in bytes. |
| `GITINCOGNITO_GUARD_CHUNK_MIN` | 64 | Smallest chunk. |
| `GITINCOGNITO_GUARD_CHUNK_MAX` | 1024 | Largest chunk. |
| `GITINCOGNITO_GUARD_CHUNK_AVG2` | 96 | Average size of the second, smaller chunk pass for short excerpts. |
| `GITINCOGNITO_GUARD_SKIP_BELOW` | 48 | Chunks shorter than this many bytes are ignored. |
| `GITINCOGNITO_GUARD_MAX_FILE_KB` | 1024 | Largest note file that is indexed, in KiB. |
| `GITINCOGNITO_GUARD_MIN_MATCHES` | 2 | Matching chunks needed to count as a leak. |
| `GITINCOGNITO_GUARD_MIN_PERCENT` | 50 | Share of a file's chunks that must match. |
| `GITINCOGNITO_GUARD_NORMALIZE` | on | Set to `0` to chunk raw bytes without normalising text. |
| `GITINCOGNITO_GUARD_KEYED` | on | Set to `0` to build the index without keyed tags. |
| `GITINCOGNITO_GUARD_WINNOW_K` | 96 | Length in bytes of the k-gram in the winnow pass. |
| `GITINCOGNITO_GUARD_WINNOW_WINDOW` | 32 | Window of the winnow pass. |
| `GITINCOGNITO_GUARD_DIFF_MAX_BYTES` | 268435456 | Largest diff the guard scans. A bigger diff fails the check, it is never treated as clean. |
| `GITINCOGNITO_GUARD_STDIN_MAX_KB` | 256 | Largest text read by `guard check --stdin`, in KiB. |
| `GITINCOGNITO_GUARD_ALLOW_MAX` | 20 | Inline allow markers honoured per scan. Past it they are ignored. |
| `GITINCOGNITO_GUARD_EXPLAIN_MAX_LINES` | 4000 | Added lines per file searched for matched line ranges. |
| `GITINCOGNITO_AGENT_HOOK_MAX_BYTES` | 16777216 | Largest tool event `agent-hook` reads. A bigger one is blocked, because it cannot be inspected. |
| `GITINCOGNITO_GUARD_ALLOW_MISSING` | unset | Set to `1` and the installed git hooks skip the check when the binary is missing. |
| `GITINCOGNITO_AIRLOCK_MODE` | block | Set to `warn` and the airlock hook prints a warning instead of blocking. |
| `GITINCOGNITO_CI_WORDS` | unset | Comma separated block words for `ci check`. |

## Guard: agent file scan

| Variable | Default | What it does |
| --- | --- | --- |
| `GITINCOGNITO_SCAN_MAX_FILE_KB` | 512 | Largest file scanned, in KiB. |
| `GITINCOGNITO_SCAN_MAX_FILES` | 2000 | Most files scanned. |
| `GITINCOGNITO_SCAN_ENTROPY_MIN` | 4.3 | Entropy a token needs to be reported as a secret. |
| `GITINCOGNITO_SCAN_ENTROPY_LEN` | 32 | Shortest token the entropy check looks at. |
| `GITINCOGNITO_SCAN_HISTORY_COMMITS` | 2000 | Most commits read in history mode. |
| `GITINCOGNITO_SCAN_HISTORY_MAX_MB` | 64 | Most history read, in MiB. |
| `GITINCOGNITO_SCAN_DOCTOR` | unset | Set to `1` to add the agent file scan to `doctor`. |

## Pack

| Variable | Default | What it does |
| --- | --- | --- |
| `GITINCOGNITO_PACK_BUDGET` | 4000 | Default token budget. |
| `GITINCOGNITO_PACK_MAX_BUDGET` | 16000 | Largest budget a caller can ask for. |
| `GITINCOGNITO_PACK_BYTES_PER_TOKEN` | 4 | Used to turn bytes into a token estimate. |
| `GITINCOGNITO_PACK_MAX_TASK_BYTES` | 4096 | Longest task text. |
| `GITINCOGNITO_PACK_MAX_FILES` | 5000 | Most note files indexed. |
| `GITINCOGNITO_PACK_MAX_FILE_BYTES` | 262144 | Largest note file indexed. |
| `GITINCOGNITO_PACK_MAX_CANDIDATES` | 60 | Sections kept before the budget cut. |
| `GITINCOGNITO_PACK_RRF_K` | 60 | Constant of the rank fusion. |
| `GITINCOGNITO_PACK_WEIGHT_BM25` | 1 | Weight of the text match rank. |
| `GITINCOGNITO_PACK_WEIGHT_PATH` | 0.5 | Weight of the path match rank. |
| `GITINCOGNITO_PACK_WEIGHT_FRESH` | 0.2 | Weight of the freshness rank. |
| `GITINCOGNITO_PACK_DEDUP_JACCARD` | 0.8 | Sections more similar than this are merged. Capped at 1. |
| `GITINCOGNITO_PACK_SHINGLE` | 3 | Words per shingle in the similarity check. |
| `GITINCOGNITO_PACK_SUMMARY_LINES` | 3 | Lines in a summary tier item. |
| `GITINCOGNITO_PACK_SUMMARY_BYTES` | 400 | Bytes in a summary tier item. |
| `GITINCOGNITO_PACK_PIN_SHARE` | 0.4 | Share of the budget that pinned folders may use. Capped at 1. |
| `GITINCOGNITO_PACK_PIN_DIRS` | `rules/` | Comma separated folders whose sections are pinned. |
| `GITINCOGNITO_PACK_GIT_LOG_COMMITS` | 500 | Commits read to rank freshness. |
| `GITINCOGNITO_PACK_EVAL_K` | 5 | Cutoff used by the pack evaluation. |
| `GITINCOGNITO_PACK_EXPLAIN_MAX` | 40 | Most dropped rows listed by `--explain`. |
| `GITINCOGNITO_PACK_CANARY_PATTERN` | built in | Regular expression for canary lines that never enter a pack. |

## MCP server

| Variable | Default | What it does |
| --- | --- | --- |
| `GITINCOGNITO_MCP_MAX_READ_BYTES` | 262144 | Largest read. |
| `GITINCOGNITO_MCP_MAX_WRITE_BYTES` | 262144 | Largest write. |
| `GITINCOGNITO_MCP_MAX_LIST_ENTRIES` | 500 | Most entries in a listing. |
| `GITINCOGNITO_MCP_MAX_RESULTS` | 20 | Most search results. |
| `GITINCOGNITO_MCP_MAX_MATCHES_PER_FILE` | 5 | Most matches per file in a search. |
| `GITINCOGNITO_MCP_MAX_SCAN_FILES` | 5000 | Most files a search reads. |
| `GITINCOGNITO_MCP_MAX_MESSAGE_BYTES` | 1048576 | Largest protocol message. |
| `GITINCOGNITO_MCP_SNIPPET_BYTES` | 200 | Length of a search snippet. |
| `GITINCOGNITO_MCP_MAX_QUERY_BYTES` | 256 | Longest search query. |
| `GITINCOGNITO_MCP_MAX_PATH_BYTES` | 512 | Longest path argument. |
| `GITINCOGNITO_MCP_MAX_SESSION_BYTES` | 8388608 | Total note text one MCP server process returns. After it, reads fail until the server restarts. |
| `GITINCOGNITO_MCP_UNTRUSTED_WRAP` | 1 | Set to `0` to stop marking note text in tool results as untrusted data. |
| `GITINCOGNITO_MCP_DISABLE_TOOLS` | unset | Comma list of MCP tool names to hide and refuse, such as `notes_write,sync`. |

## Lint

| Variable | Default | What it does |
| --- | --- | --- |
| `GITINCOGNITO_LINT_MAX_TOKENS` | 4000 | Token count above which a file is reported as too long. |
| `GITINCOGNITO_LINT_DUP_MIN_CHARS` | 40 | Shortest repeated line that counts as a duplicate. |
| `GITINCOGNITO_LINT_MAX_FILE_BYTES` | 1048576 | Largest file read. |

## Canary

| Variable | Default | What it does |
| --- | --- | --- |
| `GITINCOGNITO_CANARY_TIMEOUT_SECS` | 10 | Time limit for one URL in `canary watch`. |
| `GITINCOGNITO_CANARY_MAX_BYTES` | 2097152 | Most bytes read from one URL. |

## Attest

See [attest.md](attest.md).

| Variable | Default | What it does |
| --- | --- | --- |
| `GITINCOGNITO_ATTEST_KEY` | git signing key | SSH key used to sign a receipt. |
| `GITINCOGNITO_ATTEST_ALLOWED_SIGNERS` | `gpg.ssh.allowedSignersFile` | Allowed signers file used to verify. |
| `GITINCOGNITO_ATTEST_MAX_AGE_DAYS` | 0 (off) | Receipts older than this verify as stale. |
| `GITINCOGNITO_ATTEST_MIN_INDEX_VERSION` | 1 | Receipts made from an older index version fail verification. |
| `GITINCOGNITO_ATTEST_NOTE_SEARCH_DEPTH` | 50 | Commits searched back for a receipt note. |

## Bench

These shape the generated corpus of `bench guard` and are stored in the baseline file. See [bench.md](bench.md).

| Variable | Default | What it does |
| --- | --- | --- |
| `GITINCOGNITO_BENCH_NOTES` | 40 | Generated notes. |
| `GITINCOGNITO_BENCH_CASES` | 100 | Leak cases per transform. |
| `GITINCOGNITO_BENCH_CLEAN` | 300 | Clean diffs. |
| `GITINCOGNITO_BENCH_HARD` | 100 | Hard clean diffs. |
| `GITINCOGNITO_BENCH_NOTE_BYTES` | 6000 | Bytes per note. |
| `GITINCOGNITO_BENCH_UNIT_BYTES` | 1800 | Bytes per unit of text. |
| `GITINCOGNITO_BENCH_EDIT_PCT` | 2 | Percent of a leak that is edited. |
| `GITINCOGNITO_BENCH_REORDER_PCT` | 10 | Percent of a leak that is reordered. |
| `GITINCOGNITO_BENCH_TOL_RECALL` | 2.0 | Points recall may drop before the gate fails. |
| `GITINCOGNITO_BENCH_TOL_FP` | 1.0 | False positives per 1,000 clean diffs the gate allows to rise. |
| `GITINCOGNITO_BENCH_SWEEP_AVG` | 128,256,512 | Average chunk sizes tried by `--sweep`. |
| `GITINCOGNITO_BENCH_SWEEP_MATCHES` | 1,2,3,4 | Match counts tried by `--sweep`. |
| `GITINCOGNITO_BENCH_SWEEP_PERCENT` | 25,50,75 | Match percents tried by `--sweep`. |
