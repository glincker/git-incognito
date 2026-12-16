# git-incognito

**The leak-proof private layer for your repo.**

[![ci](https://github.com/glincker/git-incognito/actions/workflows/ci.yml/badge.svg)](https://github.com/glincker/git-incognito/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Keep private notes, plans and agent instruction files (`CLAUDE.local.md`, research, scratch docs) in a real `.incognito/` folder inside each project. It is hidden through `.git/info/exclude`, backed by a private remote you own, and restored on a new machine with one command. No tracked project file changes.

## Quickstart

```
git incognito init --remote <private-url>      # once per machine
cd ~/work/app && git incognito link            # per project
git incognito adopt notes && git incognito sync
```

New machine: `git incognito restore --all --remote <private-url>`.

Requires git 2.42 or newer. Any git remote works.

## How it fits together

```mermaid
flowchart LR
  subgraph A[Machine A]
    W[Public repo working tree]
    I[".incognito/ folder<br/>(hidden via .git/info/exclude)"]
    S[("Private store<br/>~/.incognito/store<br/>one branch per project")]
    S -- worktree --> I
    W --- I
  end
  PUB[(Public remote)]
  PRIV[(Your private remote)]
  W -- "git push" --> G{{"Leak guard<br/>(roadmap)"}}
  G -- "blocks private paths" --x PUB
  G -- "clean commits" --> PUB
  S -- "sync" --> PRIV
  subgraph B[Machine B]
    S2[("Store clone")]
    I2[".incognito/ restored"]
    S2 --> I2
  end
  PRIV -- "restore" --> S2
```

## Why

- Private notes and agent files sit untracked in shared repos, one `git add .` from a public commit.
- Hiding them normally means a `.gitignore` edit your team sees.
- A disk loss deletes notes that never lived in any remote.

## How it differs

- **Versus gitignore edits:** the rules live in `.git/info/exclude`, which is local and never committed, so teammates see nothing.
- **Versus a nested private repo or submodule:** the project's own repo does not record or know about the folder. There is no gitlink and no `.gitmodules` entry, and one store serves many projects.
- **Versus syncing notes with a cloud folder:** the notes have real git history, a private remote you choose, and an explicit `sync` and `restore`.

## Commands

All commands accept `--json`. Exit codes: 0 ok, 1 error, 2 unsafe state that needs a human.

| Command | What it does |
| --- | --- |
| `init --remote <url>` | Create the store, push a seed `main`, write the registry. |
| `link [--guard] [--store dedicated --remote <url>]` | Create the project branch and worktree, write exclude entries and the `CLAUDE.local.md` pointer, register the project. |
| `adopt [--dry-run] <folder>` | Move an existing folder into the notes, push, then remove the original. `.incognitoignore` keeps paths where they are. |
| `sync [--all] [--quiet] [--force]` | Commit and push notes. No-op when clean. Never force-pushes. |
| `restore [--all] [--remote <url>]` | Recreate the store, worktrees, exclude entries and pointers. |
| `status [--all]` | Per project: linked, dirty, ahead, last sync. |
| `doctor` | Check excludes, tracked notes, remote collisions and registry health. |
| `unlink [--force]` | Remove the worktree and exclude entries, keep the branch. |
| `hooks install [--claude] [--launchd] [--print]` | Opt in to a Claude Code Stop hook and a launchd timer running `sync --quiet`. |
| `version` | Print the version. |

## Safety rules

1. Never writes to a tracked project file, only `.git/info/exclude` and untracked files.
2. `link` and `doctor` refuse a notes remote that matches any remote of the project.
3. With `link --guard`, a pre-commit and pre-push hook blocks any staged path under `.incognito/`.
4. `sync` never force-pushes and never deletes branches.
5. `adopt` removes the original folder only after a verified push.
6. Symlinks that point out of the project are not followed.

## FAQ

**Does it change tracked files?** No. It writes `.git/info/exclude` and untracked files only.

**What if I clone the project fresh?** Run `git incognito restore --remote <private-url>`, then `link` in the new clone. Registered projects are rebuilt from the registry.

**Does it work with worktrees?** Basic use is expected to work, but worktree and monorepo hardening is on the Roadmap and not yet verified.

**Windows?** Not tested, so not supported yet.

**What about secrets?** The tool does not scan or encrypt content. Do not put secrets in notes. `doctor` warns about `.env`-like filenames. Content scanning is planned as part of the leak guard.

## Roadmap

Not shipped yet:

- Leak guard: `guard check`, `guard index`, `guard install` to block private paths and content from commits and pushes (today only `link --guard` path hooks exist).
- Adapters for AI tool file layouts.
- Worktree and monorepo hardening.
- External plugins.
- Windows support.

## Install

```
go install github.com/glincker/git-incognito/cmd/git-incognito@latest
```

Put the binary on your PATH as `git-incognito`. The former name `git-incognitor` still works.

## Contributing

```
go vet ./... && go test ./...
```

Tests use temp directories and local bare remotes only. Design notes: [docs/architecture.md](docs/architecture.md) and [docs/v0-spec.md](docs/v0-spec.md).

## License

MIT, copyright GLINCKER.
