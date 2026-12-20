# Benchmarks on a larger repo

On a synthetic repo with 5,000 files, 500 commits and 200 notes, a guard check of a 20 file diff took a median of 62 ms. A push through the pre-push hook took 229 ms, about 110 ms more than the same push without it. A sync with 50 changed notes took 406 ms.

These are wall times of whole commands, process start and git calls included. For the guard code alone, see [bench.md](bench.md): scanning one diff in process takes tens of microseconds.

## Results

Five runs, median with the fastest and slowest run. The machine is a laptop with an Apple M4 class CPU (14 cores, 36 GiB), macOS, git 2.49, local disk, local bare remotes.

| Step | Median | Fastest | Slowest |
| --- | --- | --- | --- |
| `guard check --staged`, diff of 20 files | 62 ms | 56 ms | 306 ms |
| `sync`, 50 changed notes | 406 ms | 366 ms | 1,768 ms |
| `git push` with the pre-push hook | 229 ms | 206 ms | 880 ms |
| `git push --no-verify`, same size | 119 ms | 112 ms | 360 ms |

The slowest run in each row is the first one, with cold caches. The other four stay close to the median.

## What was built

| Part | Size |
| --- | --- |
| Tracked project files | 5,000, four lines each |
| History | 500 commits |
| Private notes | 200 files of 40 lines |
| Changed per guard scan and per push | 20 files, 8 lines added each |
| Changed per sync | 50 notes, 5 lines added each |

All text is made-up words from a seeded generator. Nothing is read from your machine. The project and both remotes live in a temp folder, and `HOME`, the git config and the git identity point into it. There is no network.

## Run it yourself

```sh
sh scripts/bench-repo.sh
```

The script builds the binary into a temp folder, sets everything up, runs the steps and prints a table. A full run takes about a minute. Delete nothing afterwards: it cleans up on exit.

| Variable | Default | Meaning |
| --- | --- | --- |
| `BENCH_FILES` | 5000 | Tracked project files |
| `BENCH_NOTES` | 200 | Notes in the private store |
| `BENCH_COMMITS` | 500 | Commits of history |
| `BENCH_DIFF_FILES` | 20 | Files changed per scan and per push |
| `BENCH_SYNC_NOTES` | 50 | Notes changed per sync |
| `BENCH_RUNS` | 5 | Measured runs |
| `GIT_INCOGNITO_BIN` | built from this tree | Use another binary |

Needs `go`, `git`, `awk` and `perl`.

## Limits

- The data is synthetic. Real notes and real diffs are messier, and real files are larger than four lines.
- One machine, one run of five. Another disk, OS or git version gives other numbers. Windows is not measured.
- The remote is a local bare repo. A network remote adds its own latency to `sync` and to the push.
- The leak check here includes process start and the git diff. It is not the same number as the in process timing in [bench.md](bench.md).
- Cold first runs can be several times slower than warm ones, as the slowest column shows.
