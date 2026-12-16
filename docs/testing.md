# Testing

How the repo is tested, and how to run the heavier checks yourself.

## The normal suite

```sh
go vet ./...
go test ./...
sh scripts/ci-local.sh        # the cheap CI checks in one go
```

Tests build their own temp repos and set their own git identity. They do not read your git config and do not use the network.

## CI jobs

Required checks: `test`, `shellcheck`, `release-check`, `conventional-title` and `action`.

Extra jobs, not required, so a flaky runner never blocks a merge:

| Job | What it runs |
| --- | --- |
| `test-matrix (ubuntu-latest)` | `go test ./...` |
| `test-matrix (macos-latest)` | `go test ./...` (case-insensitive disk) |
| `test-matrix (windows-latest)` | `go test -short ./...` |
| `git-minimum` | `go test ./...` with git 2.42.0 built from the pinned tag, the oldest git the tool supports |
| `bench-gate` | `scripts/bench-gate.sh`, see below |

Tests that need symlinks or unix file modes call `testutil.NeedsSymlinks(t)` or `testutil.NeedsUnixPerms(t)`. They skip with a stated reason where the platform cannot do it, and run everywhere else.

## Fuzzing

Fuzz targets cover the code that reads outside input:

| Target | Package | Checks |
| --- | --- | --- |
| `FuzzParseTOML` | `internal/policy` | policy parser does not panic |
| `FuzzParse` | `internal/adapter` | adapter parser does not panic |
| `FuzzNormalize` | `internal/guard` | no panic, valid UTF-8 out, second pass changes nothing |
| `FuzzParseDiff` | `internal/guard` | no panic, every added line comes from the input |
| `FuzzServe` | `internal/mcp` | any input line gets an answer or is ignored |

Plain `go test` runs the seeds on every run: the `f.Add` values and the files under `testdata/fuzz/<Target>/`.

Run every target for a short time:

```sh
scripts/fuzz-short.sh                 # 20 seconds per target
FUZZ_TIME=2m scripts/fuzz-short.sh
```

Run one target:

```sh
go test ./internal/guard -run '^$' -fuzz '^FuzzNormalize$' -fuzztime 30s
```

When Go finds a crash it writes the input to `testdata/fuzz/<Target>/` in that package and the script exits 1. Fix the code, keep the file (it becomes a regression seed) and commit it with the fix.

The `fuzz` workflow runs the script every Monday and on demand (Actions, `fuzz`, Run workflow, optional time per target). If it fails, new crash files are attached to the run as the `fuzz-crashers` artifact.

## Benchmark gate

`git incognito bench guard` builds a seeded synthetic corpus and measures the real guard on it. The checked in baseline is `docs/bench-baseline.json`. See [bench.md](bench.md) for what it measures.

```sh
scripts/bench-gate.sh                 # recall and false positives against the baseline
scripts/bench-gate.sh ./base-binary   # also compare speed with another build
```

The gate fails when:

- recall on any transform drops by more than `GITINCOGNITO_BENCH_TOL_RECALL` points (default 2.0), or false positives rise by more than `GITINCOGNITO_BENCH_TOL_FP` per 1,000 clean diffs (default 1.0);
- the median time per case is more than `BENCH_TIME_PCT` percent slower than the base binary (default 50) and also more than `BENCH_TIME_FLOOR_US` microseconds slower (default 100). `BENCH_RUNS` (default 5) sets how many runs each side gets, and the median is used.

Speed depends on the machine, so it is only compared between two binaries run back to back. In CI the `bench-gate` job builds the pull request base and the head on the same runner. Without a base binary the speed check is skipped.

After an intended change in recall, refresh the baseline and review the diff:

```sh
git incognito bench guard --write-baseline docs/bench-baseline.json
```

## Windows status

CI runs `go test -short ./...` on windows-latest next to Linux and macOS. File mode bits are not enforced on Windows, so mode assertions are skipped there. Atomic replace retries with backoff because concurrent writers to one file can see "Access is denied" for a few milliseconds. Tests that change `HOME` after linking call `testutil.IsolateHome` first: registry paths under the home are stored as `~/...`, and the Windows temp dir is under the home. The full suite without `-short` has not been checked on Windows.
