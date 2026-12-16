<div align="center">

# git-incognito

**The leak-proof private layer for your repo.**

You work in a company or team repo. You want your own skills, agent rules, prompts and notes next to the code, but you can't commit them to the common repo everyone else works in. git-incognito gives you a second, private git tree inside the same folder, with its own history and its own remote. Your team sees nothing.

[![CI](https://github.com/glincker/git-incognito/actions/workflows/ci.yml/badge.svg)](https://github.com/glincker/git-incognito/actions/workflows/ci.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/glincker/git-incognito)](go.mod)
[![License: MIT](https://img.shields.io/github/license/glincker/git-incognito)](LICENSE)
[![Stars](https://img.shields.io/github/stars/glincker/git-incognito?style=flat)](https://github.com/glincker/git-incognito/stargazers)

</div>

## The use case

You work in your company's repo, or a public one, with a team. Everyone shares one repo. You can't commit your own `CLAUDE.md`, `AGENTS.md`, skills, prompts, plans or research there: it is not your call, it would clutter every teammate's checkout, and some of it is only useful to you. You don't want to lose those files either.

The usual workarounds all fail. `.gitignore` is tracked, so editing it shows up in review. Untracked files vanish with your laptop, and one `git add .` publishes them.

git-incognito keeps those files in `.incognito/` inside the same working folder. That folder has its own history and its own private remote that only you can reach. The shared repo is untouched, your teammates see nothing, and a guard blocks accidental leaks when you push.

<p align="center"><img src="docs/assets/two-trees.svg" alt="One project folder with two layers. The tracked shared layer pushes to the team remote through a leak guard. The private .incognito layer syncs to your own remote. A git exclude shield separates them." width="900"></p>

## Who it is for

| OSS contributor | Engineer on a company repo | Consultant with client repos |
| --- | --- | --- |
| Keep reproduction notes and draft replies next to the code you patch. | Keep your own skills, agent rules and scratch plans in the project without committing them to the common repo. | Give each client a `dedicated` private store with its own access list. |

## A realistic walk through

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

- **AI readiness.** Prompts, skills and rules reach Claude Code, Codex, Cursor and Copilot through adapters. Any other agent reads them over MCP.
- **Hidden from git.** The folder is excluded in `.git/info/exclude`, so no tracked file changes.
- **Leak guard.** Hooks block private paths, your block words and copies of your notes.
- **Backed up.** `sync` pushes to a remote you own, and `restore` rebuilds everything on a new laptop.
- **One store for every repo.** One private remote can back up all your projects.

<p align="center"><img src="docs/assets/how-it-works.svg" alt="Four steps: write notes in a hidden .incognito folder, keep them out of git with the exclude file, sync to a private remote, restore on a new laptop. A leak guard stops private files before the public remote." width="860"></p>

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
| Homebrew | `brew install glincker/tap/git-incognito` |
| Scoop (experimental) | `scoop bucket add glincker https://github.com/glincker/homebrew-tap` then `scoop install git-incognito` |
| Debian, Ubuntu | `sudo dpkg -i git-incognito_*.deb` |
| Fedora, RHEL | `sudo rpm -i git-incognito_*.rpm` |
| Update | `git incognito upgrade` (`--check` only reports) |

Needs git 2.42 or newer. Any git remote works. Binaries come from the release pipeline ([docs/releasing.md](docs/releasing.md)). The script installs into `~/.local/bin`, checks the sha256 and uses sudo only with `--sudo`. Windows is untested. The old name `git-incognitor` still works. More: [docs/commands.md](docs/commands.md).

## How it stays safe

- It never writes a tracked file. Hiding uses `.git/info/exclude`, not `.gitignore`.
- It never force-pushes, never deletes branches and refuses a notes remote that matches a project remote.
- The leak guard blocks private paths, words and note copies at commit and push. See [docs/guard.md](docs/guard.md).
- It does not encrypt, so keep secrets out of notes. `--no-verify` skips local hooks.

<p align="center"><img src="docs/assets/before-after.svg" alt="Without git-incognito: noisy gitignore edits, one wrong git add, lost with the laptop. With it: hidden from git, leaks blocked, backed up privately." width="640"></p>

## More use cases

- **Agent rules.** Version `CLAUDE.local.md` and similar files in the private store.
- **Prompt and skill library.** Plain files with history and a remote, next to the code they serve.
- **New laptop.** `git incognito restore --all --remote <private-url>` rebuilds every registered project.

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
