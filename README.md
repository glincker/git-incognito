<div align="center">

# git-incognito

**The leak-proof private layer for your repo.**

Working in a company or public team repo, you can't commit your own skills, agent rules, prompts and notes. git-incognito keeps them in a private git tree inside the same folder, with its own history and its own remote, and blocks them from leaking when you push.

[![CI](https://github.com/glincker/git-incognito/actions/workflows/ci.yml/badge.svg)](https://github.com/glincker/git-incognito/actions/workflows/ci.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/glincker/git-incognito)](go.mod)
[![License: MIT](https://img.shields.io/github/license/glincker/git-incognito)](LICENSE)
[![Stars](https://img.shields.io/github/stars/glincker/git-incognito?style=flat)](https://github.com/glincker/git-incognito/stargazers)

```sh
curl -fsSL https://raw.githubusercontent.com/glincker/git-incognito/main/install.sh | sh
```

`npm i -g git-incognito` &nbsp;|&nbsp; `brew install glincker/tap/git-incognito` &nbsp;|&nbsp; `bun add -g git-incognito` &nbsp;|&nbsp; [more options](#install)

<sub>Every install path works from the first tagged release. Try it without installing: `npx git-incognito version`.</sub>

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/two-trees-dark.svg"><img src="docs/assets/two-trees-light.svg" alt="One project folder with two layers. The tracked shared layer pushes to the team remote through a leak guard. The private .incognito layer syncs to your own remote. A git exclude shield separates them." width="900"></picture></p>

</div>

## The use case

Everyone shares one repo, so your own `CLAUDE.md`, `AGENTS.md`, prompts, plans and research don't belong in it. They would clutter every teammate's checkout, and some of it only helps you. You don't want to lose those files either.

The usual workarounds fail. `.gitignore` is tracked, so editing it shows up in review. Untracked files vanish with your laptop, and one `git add .` publishes them.

git-incognito keeps those files in `.incognito/`, a folder with its own history and a private remote only you can reach. The shared repo is untouched, and a guard blocks leaks when you push.

## Who it is for

| OSS contributor | Engineer on a company repo | Consultant with client repos |
| --- | --- | --- |
| Keep reproduction notes and draft replies next to the code you patch. | Keep your own skills, agent rules and scratch plans in the project without committing them to the common repo. | Give each client a `dedicated` private store with its own access list. |

## A realistic walk through

Three commands get you started:

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/terminal-dark.svg"><img src="docs/assets/terminal-light.svg" alt="Terminal output of git incognito init, link with the guard, and adopt rules, ending with an empty git status." width="720"></picture></p>

**1. Join the team repo.** Clone it as usual, then link the folder once.

```console
$ git clone git@example.com:team/app.git && cd app
$ git incognito init --remote git@example.com:you/private-notes.git   # once per machine
$ git incognito link --guard
linked app -> /home/you/work/app/.incognito
```

**2. Add your own rules and notes.** `adopt` moves a folder into `.incognito/` and leaves git with nothing to report.

```console
$ git incognito adopt rules
adopted /home/you/work/app/rules -> /home/you/work/app/.incognito/rules
$ git incognito adopt notes
adopted /home/you/work/app/notes -> /home/you/work/app/.incognito/notes
$ git status --short
$
```

**3. Commit and push as normal.** The guard runs in the hooks. Your code goes to the team remote.

```console
$ git commit -am "fix: retry" && git push
guard: clean (staged)
guard: clean (range)
```

**4. Your private layer syncs to your own remote.** Teammates see only code.

```console
$ git incognito sync && git incognito status
app: linked=true dirty=false ahead=0 last=2026-12-16T07:39:43Z
$ git ls-tree -r origin/trunk --name-only      # what the team sees
README.md
src/main.go
```

**5. Your AI tool still reads your rules.** Adapters expose `.incognito/` to each tool as untracked, git-excluded files.

```console
$ git incognito adapters apply --tool claude
create    claude   .claude/commands/review.md
create    claude   .claude/rules/team.md
create    claude   CLAUDE.local.md
```

If a private note lands in a tracked file by mistake, the commit fails:

```console
$ git commit -m "add plan"
guard: [fingerprint] src/plan.txt: 1 of 1 chunks match private notes
guard: blocked, 1 finding(s). Move the content into .incognito/ or remove it.
```

## What you get

- Prompts, skills and rules reach Claude Code, Codex, Cursor and Copilot through adapters. Any other agent reads them over MCP.
- The folder is excluded in `.git/info/exclude`, so no tracked file changes.
- Hooks block private paths, your block words and copies of your notes.
- `sync` pushes to a remote you own, and `restore` rebuilds everything on a new laptop.
- One private remote can back up all your projects.

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/how-it-works-dark.svg"><img src="docs/assets/how-it-works-light.svg" alt="Four steps: write notes in a hidden .incognito folder, keep them out of git with the exclude file, sync to a private remote, restore on a new laptop. A leak guard stops private files before the public remote." width="860"></picture></p>

## Works with

<p align="center">
<a href="https://claude.com/claude-code"><img src="https://cdn.jsdelivr.net/gh/glincker/thesvg@v3.1.0/public/icons/claude-code/default.svg" height="36" alt="Claude Code"></a>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="https://cdn.jsdelivr.net/gh/glincker/thesvg@v3.1.0/public/icons/codex/dark.svg"><img src="https://cdn.jsdelivr.net/gh/glincker/thesvg@v3.1.0/public/icons/codex/light.svg" height="36" alt="OpenAI Codex"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="https://cdn.jsdelivr.net/gh/glincker/thesvg@v3.1.0/public/icons/cursor/dark.svg"><img src="https://cdn.jsdelivr.net/gh/glincker/thesvg@v3.1.0/public/icons/cursor/light.svg" height="36" alt="Cursor"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="https://cdn.jsdelivr.net/gh/glincker/thesvg@v3.1.0/public/icons/windsurf/dark.svg"><img src="https://cdn.jsdelivr.net/gh/glincker/thesvg@v3.1.0/public/icons/windsurf/light.svg" height="36" alt="Windsurf"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="https://cdn.jsdelivr.net/gh/glincker/thesvg@v3.1.0/public/icons/github-copilot/dark.svg"><img src="https://cdn.jsdelivr.net/gh/glincker/thesvg@v3.1.0/public/icons/github-copilot/light.svg" height="36" alt="GitHub Copilot"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="https://cdn.jsdelivr.net/gh/glincker/thesvg@v3.1.0/public/icons/model-context-protocol/dark.svg"><img src="https://cdn.jsdelivr.net/gh/glincker/thesvg@v3.1.0/public/icons/model-context-protocol/light.svg" height="36" alt="Model Context Protocol"></picture>
</p>

<p align="center"><sub>Stable adapters: Claude Code, Codex, Cursor, GitHub Copilot. Windsurf is experimental. Logos come from <a href="https://thesvg.org">thesvg</a> through the jsDelivr CDN and belong to their owners.</sub></p>

```sh
git incognito adapters apply --dry-run          # preview all stable adapters
git incognito mcp config --client claude        # also: cursor, generic
```

Details: [adapters](docs/adapters.md), [MCP server](docs/mcp.md).

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/glincker/git-incognito/main/install.sh | sh
```

| Method | Command |
| --- | --- |
| npm | `npm i -g git-incognito` (try it first: `npx git-incognito version`) |
| pnpm | `pnpm add -g git-incognito` (one-off: `pnpm dlx git-incognito`) |
| Yarn | Classic: `yarn global add git-incognito`. Berry: `yarn dlx git-incognito` |
| Bun | `bun add -g git-incognito` (one-off: `bunx git-incognito`) |
| Homebrew | `brew install glincker/tap/git-incognito` |
| Scoop (experimental) | `scoop bucket add glincker https://github.com/glincker/homebrew-tap` then `scoop install git-incognito` |
| Debian, Ubuntu | `sudo dpkg -i git-incognito_*.deb` |
| Fedora, RHEL | `sudo rpm -i git-incognito_*.rpm` |
| Update | `git incognito upgrade` for the script install (`--check` only reports). Package managers update themselves: `npm update -g git-incognito`, `brew upgrade git-incognito` |

The npm package ships the prebuilt binary through per-platform packages, so it needs no install scripts and no Go. Do not install with `--omit=optional`, or the binary is skipped. Needs git 2.42 or newer. Any git remote works. Binaries come from the release pipeline ([docs/releasing.md](docs/releasing.md)). The script installs into `~/.local/bin`, checks the sha256 and uses sudo only with `--sudo`. Windows is untested. The old name `git-incognitor` still works. More: [docs/commands.md](docs/commands.md).

## How it stays safe

- It never writes a tracked file. Hiding uses `.git/info/exclude`, not `.gitignore`.
- It never force-pushes, never deletes branches and refuses a notes remote that matches a project remote.
- The leak guard blocks private paths, words and note copies at commit and push. See [docs/guard.md](docs/guard.md).
- It does not encrypt, so keep secrets out of notes. `--no-verify` skips local hooks.

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/before-after-dark.svg"><img src="docs/assets/before-after-light.svg" alt="Without git-incognito: noisy gitignore edits, one wrong git add, lost with the laptop. With it: hidden from git, leaks blocked, backed up privately." width="640"></picture></p>

## FAQ

**Does it change tracked files?** No. It writes `.git/info/exclude` and untracked files only.

**Why not `.gitignore`?** `.gitignore` is tracked, so your team sees the change. `.git/info/exclude` is local.

**What if I clone the project fresh?** Run `git incognito restore --remote <private-url>`, then `link` in the new clone.

**Can two machines edit the same notes?** Not safely yet. `sync` pushes and `restore` rebuilds, but there is no merge.

More answers: [docs/faq.md](docs/faq.md).

## Roadmap

Not shipped yet: pull and merge across devices, tests for linked worktrees and monorepo subfolders, a commit-msg hook (the guard scans messages only in `--range` checks today), external plugins, per-branch scopes and Windows support.

## Contributing

```sh
go vet ./... && go test ./...
```

Tests use temp directories and local bare remotes only. Open an issue before a large change. Design notes: [docs/architecture.md](docs/architecture.md), [docs/v0-spec.md](docs/v0-spec.md).

## License

[MIT](LICENSE), copyright GLINCKER.

If this saves you from one leaked note, a star on the repo helps other people find it.
