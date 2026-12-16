# Policy as code

One declarative file describes how a project's private layer behaves, so a fresh clone or a new machine becomes ready with `git incognito up`.

## Where the file lives

| Layer | Path | Notes |
| --- | --- | --- |
| defaults | built in | thresholds match the guard defaults |
| user | `$GITINCOGNITO_HOME/incognito.toml` | optional base for every project |
| project | `<project>/.incognito/incognito.toml` | lives in the private tree, the shared repo never sees it |

Merge rules: a scalar set by a later layer replaces the earlier one (project wins). A list is the ordered, deduplicated union of all layers, so a project can add guard words but cannot silently drop one the user base blocks. Environment variables such as `GITINCOGNITO_GUARD_MIN_MATCHES` still override guard thresholds at run time; `policy explain` shows when one does, and the digest ignores them.

## Example

```toml
schema = 1                     # only schema 1 is read
version = "2026-12-16"         # free text, your own policy version

[store]
mode = "central"               # or "dedicated"
remote = "git@example.com:you/private-notes.git"

[private]
adopt = ["notes", "plans"]     # project folders moved into the private tree
globs = ["scratch/**"]         # project paths that must never be committed

[guard]
block = ["CLAUDE.local.md"]    # path globs the guard blocks
words = ["codename-falcon"]   # words the guard blocks
min_matches = 2                # GITINCOGNITO_GUARD_MIN_MATCHES
min_percent = 50               # GITINCOGNITO_GUARD_MIN_PERCENT
chunk_avg = 256                # also chunk_min, chunk_max, skip_below, max_file_kb

[adapters]
enable = ["claude", "codex"]   # ids from: git incognito adapters list
[adapters.codex]
max_bytes = 32768              # per-tool option, kept in the policy and digest

[sync]
cadence = "10m"                # "off" or a duration of at least 1m

[canary]
enabled = false
style = "uuid"                 # uuid, hex or words
```

`private.globs` are added to the guard block list. Unknown keys, wrong types and a bad `schema` are errors; the parser reads a TOML subset (tables, strings, integers, booleans, one-line string arrays).

## Commands

| Command | What it does |
| --- | --- |
| `policy lint [--json]` | schema errors with line numbers, unknown keys, risky settings (notes remote equal to a project remote, password in a remote, very low thresholds, whole-project globs). Exit 1 on errors |
| `policy explain [--json]` | the effective policy and where each value came from (default, user, project with line) |
| `policy digest [--json]` | sha256 of the effective policy, stored under the state home so a change is reported next time |
| `up [--dry-run] [--json] [--remote url]` | make this clone ready, see below |

## What `up` does

In order: ensure the store (restore from the private remote when it already has branches, else create it), link the project with guard hooks, reload the policy (the project file only exists after the link), merge guard rules into the registry, adopt the declared folders, apply the declared adapters, install hooks, build the guard index, stamp the digest. `--dry-run` prints the plan and writes nothing.

It is safe to rerun: finished steps report `ok`. It never writes tracked files, never force-pushes, refuses a notes remote that equals a project remote, and adopt keeps the original folder until the push is verified. Policy thresholds apply to the index build in `up`; hooks keep reading the environment. Adopting folders needs the central store.
