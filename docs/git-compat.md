# Git compatibility

git-incognito shells out to your `git`. Every call goes through `internal/git`, so these rules hold everywhere.

## Supported versions

git 2.42 or newer. That is the first release with `git worktree add --orphan`, which the notes store needs. On an older git the commands stop early:

```
git 2.42 or newer required, found 2.39.5
```

The probe parses `git --version` and ignores distro suffixes such as `(Apple Git-154)` or `.windows.1`.

## How git is run

- Stdout and stderr are kept apart. Only stdout is parsed. Stderr is capped at 64 KB and shown in the error message when a command fails, so a warning never ends up in a file list.
- The environment is cleaned first. Variables a git hook sets (`GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_PREFIX`, `GIT_COMMON_DIR`, `GIT_NAMESPACE`, `GIT_QUARANTINE_PATH`, `GIT_CONFIG_PARAMETERS`) are dropped, so a call made from inside a hook acts on the repo you named, not the one that fired the hook. Your identity and `GIT_CONFIG_*` settings are kept.
- Fixed settings: `LC_ALL=C`, `GIT_TERMINAL_PROMPT=0` (no password prompt), `GIT_OPTIONAL_LOCKS=0` (read commands do not take the index lock), no pager, and `core.quotepath=false` so non-ASCII file names are not escaped.
- Each call has a timeout and the child is killed when it expires or when the caller cancels.

## Environment variables

| Variable | Default | Effect |
| --- | --- | --- |
| `GITINCOGNITO_GIT_TIMEOUT_SECS` | `120` | Per-call limit. `0` turns it off. |
| `GITINCOGNITO_GIT_MAX_RECORD_BYTES` | `16777216` | Largest single line or NUL record a stream accepts. |

## Large output

`git.Start` returns a stream that reads stdout line by line (`Lines`) or NUL by NUL (`Records`). It holds one record at a time, so a 50 MB listing does not sit in memory. The test suite streams 50 MB and checks that the process allocates well under 16 MB.

## Capability checks

`git.Probe` returns the version and `Version.Has` answers whether a feature exists: `worktree-orphan` (2.42), `ls-files-format` (2.38), `end-of-options` (2.24).
