<div align="center">

# git-incognito

**A second, private git for your repo.**

Keep notes, plans, prompts and AI agent files inside your project, hidden from git, backed up to a private remote you own.

[![CI](https://github.com/glincker/git-incognito/actions/workflows/ci.yml/badge.svg)](https://github.com/glincker/git-incognito/actions/workflows/ci.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/glincker/git-incognito)](go.mod)
[![License: MIT](https://img.shields.io/github/license/glincker/git-incognito)](LICENSE)
[![Stars](https://img.shields.io/github/stars/glincker/git-incognito?style=flat)](https://github.com/glincker/git-incognito/stargazers)
[![Last commit](https://img.shields.io/github/last-commit/glincker/git-incognito)](https://github.com/glincker/git-incognito/commits)

</div>

<p align="center"><img src="docs/assets/how-it-works.svg" alt="A public repo with a hidden .incognito folder backed by a private store and a private remote" width="860"></p>

## Quickstart

```sh
git incognito init --remote <private-url>     # once per machine
cd ~/work/app && git incognito link           # once per project
git incognito adopt notes && git incognito sync
```

What you see afterwards (real output):

```console
$ git incognito link
linked app -> /home/you/work/app/.incognito
$ git incognito adopt notes
adopted /home/you/work/app/notes -> /home/you/work/app/.incognito/notes
$ git status --short          # nothing: no tracked file changed, nothing untracked shown
$ git incognito status
app: linked=true dirty=false ahead=0 last=2026-12-16T07:20:15Z
```

New machine: `git incognito restore --all --remote <private-url>`. Requires git 2.42 or newer. Any git remote works.

## What it solves

- **Notes one `git add .` away from a public commit.** Research, plans and scratch files sit untracked in shared repos until the day they are staged by accident.
- **Ignoring them leaks the habit.** Editing `.gitignore` for your private files shows up in the diff your team reviews.
- **Agent instruction files do not belong in history.** Files like `CLAUDE.local.md` are personal, and you still want them versioned.
- **A dead laptop takes your notes with it.** Untracked files live in no remote, so one disk failure erases them.

## How it works

You get a real folder, `.incognito/`, inside the project. It is a git worktree of a private store, so it has history, branches and a remote of its own. The public repo never learns about it, because `.git/info/exclude` (local, never committed) hides it and no tracked file is touched.

1. `link` creates the project branch and worktree and writes the exclude entries.
2. `adopt` moves a folder you already have into the notes, and removes the original only after a verified push.
3. `sync` commits and pushes the notes to your private remote.
4. `restore` rebuilds the store, worktrees and excludes on a new machine from that remote.

**Two store modes** (`link --store`):

| Mode | Layout | Pick it when |
| --- | --- | --- |
| `central` (default) | One private repo, one orphan branch per project, a registry on `main`. | You have many projects and want one remote to back up. |
| `dedicated` | A separate private repo for one project (`--remote <url>`). | A client or team needs its own access boundary. |

Design details and a Mermaid version of the diagram: [docs/architecture.md](docs/architecture.md).

## How it secures

- Hidden through `.git/info/exclude`, so there is no `.gitignore` change and no tracked file change.
- `link` and `doctor` refuse a notes remote that matches any remote of the project.
- `sync` never force-pushes and never deletes branches.
- `adopt` removes originals only after a verified push.
- Symlinks that point out of the project are not followed.
- Optional `link --guard` installs pre-commit and pre-push hooks that block staged paths under `.incognito/`.
- `restore` never replaces a missing project branch with an empty one.

The content-level leak guard is not shipped yet, see the [Roadmap](#roadmap). The tool does not scan or encrypt content, so keep secrets out of notes.

## Use cases

**OSS contributor with private research.** Keep reproduction notes, benchmarks and draft replies next to the code you are patching. Upstream never sees them, and you never touch their `.gitignore`.

**Team repo, personal notes.** Your scratch plans live in the project folder where your editor finds them. Teammates see no new files and no config change.

**Agent instructions you do not want committed.** Keep `CLAUDE.local.md` and similar files versioned in the private store instead of untracked and unprotected.

**A prompts and skills library per project.** Store prompts and skill files as plain files in `.incognito/`, with history and a remote, next to the code they were written for.

**One common notes repo for 30 projects.** The `central` store keeps every project on its own orphan branch of a single private repo, so one remote backs up everything.

**New laptop, one command.** `git incognito restore --all --remote <private-url>` recreates the store, the worktrees and the exclude entries for every registered project.

**Client work with confidential plans.** Use a `dedicated` store per client so each set of notes has its own private repo and its own access list.

## Works with

<p align="center">
<a href="https://claude.com/claude-code"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/claude-code.svg"><img src="docs/assets/logos/claude-code.svg" height="40" alt="Claude Code"></picture></a>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/codex-dark.svg"><img src="docs/assets/logos/codex-light.svg" height="40" alt="OpenAI Codex"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/cursor-dark.svg"><img src="docs/assets/logos/cursor-light.svg" height="40" alt="Cursor"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/windsurf-dark.svg"><img src="docs/assets/logos/windsurf-light.svg" height="40" alt="Windsurf"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/copilot-dark.svg"><img src="docs/assets/logos/copilot-light.svg" height="40" alt="GitHub Copilot"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/mcp-dark.svg"><img src="docs/assets/logos/mcp-light.svg" height="40" alt="Model Context Protocol"></picture>
</p>

<p align="center"><sub>Claude Code, Codex, Cursor, Windsurf, GitHub Copilot, Model Context Protocol. Today any tool that reads files from your project folder works, and <code>hooks install --claude</code> adds a sync hook for Claude Code. Dedicated adapters for these tools and an MCP server are planned, not shipped. Logos belong to their owners.</sub></p>

## Install

```sh
go install github.com/glincker/git-incognito/cmd/git-incognito@latest
```

Put the binary on your `PATH` as `git-incognito`, then run it as `git incognito`. The former name `git-incognitor` still works. Windows is untested, so not supported yet.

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
2. Never force-pushes and never deletes branches.
3. Refuses a notes remote that matches any remote of the project.
4. `adopt` removes the original folder only after a verified push.
5. Symlinks that point out of the project are not followed.

## FAQ

**Does it change tracked files?** No. It writes `.git/info/exclude` and untracked files only.

**Why not a `.gitignore` entry?** `.gitignore` is tracked, so your team sees the change. `.git/info/exclude` is local.

**Why not a submodule or nested repo?** The project records no gitlink and no `.gitmodules` entry, and one store can serve many projects.

**What if I clone the project fresh?** Run `git incognito restore --remote <private-url>`, then `link` in the new clone.

**Can two machines edit the same notes?** `sync` pushes and `restore` rebuilds. Merging edits made on two devices is not implemented, see the Roadmap.

**Does it work with worktrees and monorepos?** Basic use is expected to work. Hardening is on the Roadmap and not verified.

**What about secrets?** The tool does not scan or encrypt content. `doctor` warns about `.env`-like filenames.

## Roadmap

In development on other branches, not shipped:

- **Leak guard:** `guard check`, `guard index` and `guard install` to block private paths and content from commits and pushes. Today only `link --guard` path hooks exist.
- **AI tool adapters:** Claude Code, Codex, Cursor and others.
- **MCP server** so agents can read and write notes.
- **Prompts and skills management** commands.
- **Worktree and monorepo hardening.**
- **Pull and merge across devices** for notes edited on more than one machine.
- **External plugins.**
- **Windows support.**

## Contributing

```sh
go vet ./... && go test ./...
```

Tests use temp directories and local bare remotes only. Please open an issue before a large change. Design notes: [docs/architecture.md](docs/architecture.md) and [docs/v0-spec.md](docs/v0-spec.md).

## License

[MIT](LICENSE), copyright GLINCKER.

If git-incognito keeps your notes out of a public commit, a star helps other people find it.
