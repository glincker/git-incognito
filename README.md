<div align="center">

# git-incognito

**The leak-proof private layer for your repo.**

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
- The leak guard blocks private paths, block words and copies of your notes before they reach a commit or a push, see [Leak guard](#leak-guard).
- `restore` never replaces a missing project branch with an empty one.

The tool does not encrypt content, so keep secrets out of notes.

## Leak guard

Pre-commit and pre-push hooks run `guard check`, which blocks:

- any staged path under `.incognito/` and the managed link targets,
- paths you list with `guard block`,
- words you list with `guard words` (case-insensitive, in added lines and commit messages),
- added text that shares enough content chunks with your notes (a fingerprint index, so renamed or lightly edited copies match; chunks are hashes, not text).

```sh
git incognito guard install                    # pre-commit and pre-push hooks (or: link --guard)
git incognito guard check --staged             # default; also: --range <base>..<head>
git incognito guard block add "internal/**"    # also: list, rm
git incognito guard words add "project-codename"
git incognito guard index                      # rebuild the fingerprints (sync refreshes them)
```

Exit code 2 means blocked. `--json` prints a versioned report. If the binary is missing the hooks refuse, unless `GITINCOGNITOR_GUARD_ALLOW_MISSING=1`. Details: [docs/guard.md](docs/guard.md).

## AI tool adapters

Keep prompts, skills and rules once in `.incognito/` and expose them to each tool as untracked, git-excluded links or generated files.

```text
.incognito/prompts/            one markdown file each
.incognito/skills/<name>/      SKILL.md inside
.incognito/rules/              one markdown file each
```

| Tool | Status | Target |
| --- | --- | --- |
| Claude Code | stable | `.claude/skills`, `.claude/commands`, `.claude/rules`, `CLAUDE.local.md` pointer |
| Codex | stable | `AGENTS.override.md` (merged, 32 KiB cap) |
| Cursor | stable | `.cursor/rules/<name>.mdc` |
| GitHub Copilot | stable | `.github/copilot-instructions.md` |
| Windsurf | experimental | `.windsurf/rules/` |

```sh
git incognito adapters list
git incognito adapters apply --dry-run          # stable adapters; add --tool windsurf to opt in
git incognito adapters apply --tool claude
git incognito adapters status                   # also: remove, layout
```

Apply refuses to overwrite a file your project already tracks. Details: [docs/adapters.md](docs/adapters.md).

## MCP server

A small stdio server lets an agent read your private notes without copying them into the repo.

```sh
git incognito mcp config --client claude        # prints a paste-ready config (claude, cursor, generic)
git incognito mcp serve                         # read-only by default, run from a linked project
git incognito mcp serve --mode standard         # also offers notes_write and sync
```

Read-only tools: `notes_status`, `notes_list`, `notes_read`, `notes_search`. Details: [docs/mcp.md](docs/mcp.md).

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

<p align="center"><sub>Adapters ship for Claude Code, Codex, Cursor and GitHub Copilot, Windsurf is experimental, and the MCP server ships. Any other tool that reads files from your project folder works too. Logos belong to their owners.</sub></p>

## Install

Binaries are built by the release pipeline ([docs/releasing.md](docs/releasing.md)) and are available from the first release. The shell installer and package managers work once a release exists.

```sh
curl -fsSL https://raw.githubusercontent.com/glincker/git-incognito/main/install.sh | sh
```

| Method | Command |
| --- | --- |
| Homebrew | `brew install glincker/tap/git-incognito` |
| Scoop (Windows, experimental) | `scoop bucket add glincker https://github.com/glincker/homebrew-tap` then `scoop install git-incognito` |
| Debian, Ubuntu | `sudo dpkg -i git-incognito_*.deb` |
| Fedora, RHEL | `sudo rpm -i git-incognito_*.rpm` |
| Manual | download the archive for your platform from the releases page, verify it, put `git-incognito` on your `PATH` |

The script installs into `~/.local/bin` (`INSTALL_DIR` to change), checks the sha256, never uses sudo unless you pass `--sudo`, and supports `--version`, `--dry-run` and `--uninstall`. Update later with `git incognito upgrade` (`--check` only reports; it points you to your package manager for Homebrew, Scoop, deb or rpm installs). Run the tool as `git incognito`. The former name `git-incognitor` still works. Windows is untested.

Contributors only: `go install github.com/glincker/git-incognito/cmd/git-incognito@latest`.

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
| `guard check`, `index`, `install`, `block`, `words` | Leak guard, see above. |
| `adapters list`, `apply`, `status`, `remove`, `layout` | Expose prompts, skills and rules to AI tools. |
| `mcp serve`, `mcp config` | MCP server and client config. |
| `upgrade [--check]` | Replace the binary with the latest release. |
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

**Does it work with worktrees and monorepos?** The project root comes from `git rev-parse --show-toplevel`. Linked worktrees and monorepo subfolders have no tests yet, see the Roadmap.

**What about secrets?** The tool does not encrypt content. `doctor` warns about `.env`-like filenames, and the guard blocks your own words and note copies, not secret formats in general.

## Roadmap

Not shipped:

- **Worktree and monorepo hardening** (linked worktrees and subfolders are untested).
- **Pull and merge across devices** for notes edited on more than one machine.
- **External plugins.**
- **Windows support.**
- **commit-msg hook** (the guard scans messages only in `--range` checks today).
- **Per-branch scopes.**

## Contributing

```sh
go vet ./... && go test ./...
```

Tests use temp directories and local bare remotes only. Please open an issue before a large change. Design notes: [docs/architecture.md](docs/architecture.md) and [docs/v0-spec.md](docs/v0-spec.md).

## License

[MIT](LICENSE), copyright GLINCKER.

If git-incognito keeps your notes out of a public commit, a star helps other people find it.
