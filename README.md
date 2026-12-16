<div align="center">

# git-incognito

**Your private AI context, hidden from git and guarded from leaks.**

Keep prompts, skills, rules and notes in your project. Claude Code, Codex, Cursor and Copilot can read them. Your public repo never sees them.

[![CI](https://github.com/glincker/git-incognito/actions/workflows/ci.yml/badge.svg)](https://github.com/glincker/git-incognito/actions/workflows/ci.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/glincker/git-incognito)](go.mod)
[![License: MIT](https://img.shields.io/github/license/glincker/git-incognito)](LICENSE)
[![Stars](https://img.shields.io/github/stars/glincker/git-incognito?style=flat)](https://github.com/glincker/git-incognito/stargazers)
[![Last commit](https://img.shields.io/github/last-commit/glincker/git-incognito)](https://github.com/glincker/git-incognito/commits)

<img src="docs/assets/how-it-works.svg" alt="Four steps: write notes in a hidden .incognito folder, keep them out of git, sync them to a private remote, restore them on a new laptop. A leak guard stops private files before the public remote." width="860">

</div>

## The problem

- One `git add .` can publish your private notes and agent rules.
- Hiding them with `.gitignore` shows up in the diff your team reviews.
- A dead laptop takes every untracked file with it.

<p align="center"><img src="docs/assets/before-after.svg" alt="Without git-incognito: noisy gitignore edits, one wrong git add, lost with the laptop. With it: hidden from git, leaks blocked, backed up privately." width="640"></p>

## What you get

- **Private context for your AI tools.** Prompts, skills and rules reach each tool through adapters, and any agent can read them over MCP.
- **Hidden from git.** The folder is excluded locally, so no tracked file changes.
- **Leak guard.** Hooks block private paths, your block words and copies of your notes.
- **Backed up.** `sync` pushes to a private remote you own, and `restore` rebuilds it all.
- **One private store for every repo.** One remote backs up all your projects.
- **Works with teams.** Teammates see no new files and no config change.

## Try it in 30 seconds

```sh
git incognito init --remote <private-url>     # once per machine
cd ~/work/app && git incognito link           # once per project
git incognito adopt notes && git incognito sync
```

Real output:

```console
$ git incognito link
linked app -> /home/you/work/app/.incognito
$ git incognito adopt notes
adopted /home/you/work/app/notes -> /home/you/work/app/.incognito/notes
$ git status --short          # nothing: no tracked file changed, nothing untracked shown
$ git incognito status
app: linked=true dirty=false ahead=0 last=2026-12-16T07:20:15Z
```

Needs git 2.42 or newer. Any git remote works.

## AI-ready

Put your prompts, skills and rules in `.incognito/` once. Adapters expose them to each tool as untracked, git-excluded files.

<p align="center">
<a href="https://claude.com/claude-code"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/claude-code.svg"><img src="docs/assets/logos/claude-code.svg" height="40" alt="Claude Code"></picture></a>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/codex-dark.svg"><img src="docs/assets/logos/codex-light.svg" height="40" alt="OpenAI Codex"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/cursor-dark.svg"><img src="docs/assets/logos/cursor-light.svg" height="40" alt="Cursor"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/windsurf-dark.svg"><img src="docs/assets/logos/windsurf-light.svg" height="40" alt="Windsurf"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/copilot-dark.svg"><img src="docs/assets/logos/copilot-light.svg" height="40" alt="GitHub Copilot"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/logos/mcp-dark.svg"><img src="docs/assets/logos/mcp-light.svg" height="40" alt="Model Context Protocol"></picture>
</p>

<p align="center"><sub>Stable adapters: Claude Code, Codex, Cursor, GitHub Copilot. Windsurf is experimental. Logos belong to their owners.</sub></p>

Before, your agent rules sat untracked and unbacked, one commit from public. After, they live in `.incognito/rules/`:

```sh
git incognito adapters apply --tool claude      # links into .claude/ and CLAUDE.local.md
git incognito adapters apply --dry-run          # preview all stable adapters first
```

Any other agent can read the notes over MCP. Read-only is the default:

```sh
git incognito mcp config --client claude        # also: cursor, generic
```

```json
{ "mcpServers": { "git-incognito": { "type": "stdio", "command": "git-incognito", "args": ["mcp", "serve"] } } }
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

Binaries come from the release pipeline ([docs/releasing.md](docs/releasing.md)) and exist from the first release. The script installs into `~/.local/bin`, checks the sha256 and only uses sudo with `--sudo`. Windows is untested. The old name `git-incognitor` still works. More: [docs/commands.md](docs/commands.md).

## How it stays safe

- It never writes a tracked file. Hiding uses `.git/info/exclude`, not `.gitignore`.
- It never force-pushes, never deletes branches and refuses a notes remote that matches a project remote.
- The leak guard blocks private paths, words and note copies at commit and push. See [docs/guard.md](docs/guard.md).
- It does not encrypt, so keep secrets out of notes. More: [docs/faq.md](docs/faq.md).

## Use cases

- **OSS contributor.** Keep reproduction notes and draft replies next to the code you patch.
- **Team repo.** Your scratch plans sit in the project folder and teammates see nothing.
- **Agent rules.** Version `CLAUDE.local.md` and similar files in the private store.
- **Prompt and skill library.** Plain files with history and a remote, next to the code they serve.
- **New laptop.** `git incognito restore --all --remote <private-url>` rebuilds every registered project.
- **Client work.** Use a `dedicated` store per client, so each has its own private repo and access list.

## FAQ

**Does it change tracked files?** No. It writes `.git/info/exclude` and untracked files only.

**Why not `.gitignore`?** `.gitignore` is tracked, so your team sees the change. `.git/info/exclude` is local.

**What if I clone the project fresh?** Run `git incognito restore --remote <private-url>`, then `link` in the new clone.

**Can two machines edit the same notes?** Not safely yet. `sync` pushes and `restore` rebuilds, but there is no merge.

More answers: [docs/faq.md](docs/faq.md).

## Roadmap

Not shipped yet:

- Pull and merge across devices.
- Tests for linked worktrees and monorepo subfolders.
- A commit-msg hook (the guard scans messages only in `--range` checks today).
- External plugins and per-branch scopes.
- Windows support.

## Contributing

```sh
go vet ./... && go test ./...
```

Tests use temp directories and local bare remotes only. Open an issue before a large change. Design notes: [docs/architecture.md](docs/architecture.md), [docs/v0-spec.md](docs/v0-spec.md).

## License

[MIT](LICENSE), copyright GLINCKER.

If git-incognito keeps your notes out of a public commit, a star helps other people find it.
