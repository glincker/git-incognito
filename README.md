<div align="center">

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/lockup-on-dark.svg">
    <img src="assets/brand/lockup-on-light.svg" alt="git-incognito" width="340">
  </picture>
  <br>
  <b>The leak-proof private layer for your repo.</b>
  <br>
  You can't commit your own agent files to the team repo, and if you try, one slip leaks them. git-incognito keeps a second private git tree in the same folder, with its own history and remote, and blocks the leak before it leaves your machine.
</p>

<p align="center">
<a href="https://github.com/glincker/git-incognito/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/glincker/git-incognito/actions/workflows/ci.yml/badge.svg"></a> <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/glincker/git-incognito"></a> <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/github/license/glincker/git-incognito"></a> <a href="https://github.com/glincker/git-incognito/stargazers"><img alt="Stars" src="https://img.shields.io/github/stars/glincker/git-incognito?style=flat"></a> <a href="https://www.npmjs.com/package/git-incognito"><img alt="npm version" src="https://img.shields.io/npm/v/git-incognito?logo=npm&label=npm"></a> <a href="https://github.com/glincker/homebrew-tap"><img alt="Homebrew" src="https://img.shields.io/badge/homebrew-glincker%2Ftap-fbb040?logo=homebrew&logoColor=white"></a> <a href="https://github.com/glincker/git-incognito/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/glincker/git-incognito?label=release"></a>
</p>

<p align="center"><img src="docs/assets/hero.gif" alt="git-incognito: private notes that never reach your public repo. Four agent files (CLAUDE.md, .cursorrules, AGENTS.md, copilot-instructions.md) sit locked on a public repo card and a push rejected layer blocks the push." width="900"></p>

```sh
curl -fsSL https://raw.githubusercontent.com/glincker/git-incognito/main/install.sh | sh
```

Or with Homebrew: `brew install glincker/tap/git-incognito`. Or with npm, no install step: `npx git-incognito version`. Also live: Scoop, pnpm, Yarn, Bun, direct download, `.deb` and `.rpm`. See the [install table](#install). Check it with `git-incognito --version`. For help run `git incognito help`, `git incognito -h` or `git-incognito --help` (plain `git incognito --help` is eaten by git).

<sub>[npm package](https://www.npmjs.com/package/git-incognito) | [download stats](https://npm-stat.com/charts.html?package=git-incognito) | [latest release](https://github.com/glincker/git-incognito/releases/latest)</sub>

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/two-trees-dark.svg"><img src="docs/assets/two-trees-light.svg" alt="One project folder with two layers. The tracked shared layer pushes to the team remote through a leak guard. The private .incognito layer syncs to your own remote. A git exclude shield separates them." width="900"></picture></p>

</div>

## The problem

Your `CLAUDE.md`, `AGENTS.md`, prompts, plans and research don't belong in the team repo. Teammates don't want them, and some of it only helps you. But they live in your project folder, one `git add .` away from a public push.

The usual workarounds fail:

- `.gitignore` is tracked, so editing it shows up in review.
- Untracked files vanish with your laptop and are still one `git add .` from leaking.
- Agent tools can save credentials into local settings files, and those files get committed.

git-incognito keeps those files in `.incognito/`, a folder with its own history and a private remote only you can reach. The shared repo stays untouched. A guard blocks leaks at commit and push, and the airlock blocks them in agent tool calls. Why this works: [docs/why-private-layer.md](docs/why-private-layer.md).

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

**4. Your private layer syncs to your own remote.**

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

## How it compares

Short version: the others hide or lock files. git-incognito gives them their own history, sync and a leak check.

| | Own history and remote | Keeps files out of the shared repo | Blocks a leak at push | Plain git |
| --- | --- | --- | --- | --- |
| `.git/info/exclude` | no | yes | no | yes |
| [git-crypt](https://www.agwa.name/projects/git-crypt) | no, same repo | no, encrypted copies are committed | no | yes |
| [jj](https://docs.jj-vcs.dev/latest/config/) private commits | no, same repo | no, but `git.private-commits` makes jj refuse to push them | for those commits | no, it is another tool |
| git-incognito | yes | yes | yes, pre-push guard | yes |

The jj row is about its `git.private-commits` setting. jj is a good tool and is Git compatible. Pick it if you want a new workflow. Pick git-incognito if you want to keep using git as it is. More tools in [how it compares](docs/comparison.md).

## What you get

| Capability | In plain words | Docs |
| --- | --- | --- |
| Private layer | Notes in `.incognito/`, hidden through `.git/info/exclude`, synced to your own remote. `restore` rebuilds it on a new laptop. | [commands](docs/commands.md) |
| Leak guard | Hooks block private paths, your block words and copies of your notes. On a synthetic benchmark, recall is 99 to 100 percent for 11 of 12 edits (lowercase, reflow, comment wrapping) and 82 percent for a quarter excerpt. | [guard](docs/guard.md), [bench](docs/bench.md) |
| Known matches | A finding names the matched line ranges, never the text. Accept a known match with a baseline or an inline `gi:allow` marker that needs a reason. | [guard](docs/guard.md#accept-a-known-match) |
| Agent airlock | Blocks a commit message, PR body or web call from an agent when it copies a private note. Claude Code only. | [airlock](docs/airlock.md) |
| Secret scan | Finds tokens in agent config files and their git history. | [guard-scan](docs/guard-scan.md) |
| Canary markers | Plant a marker in a note. Find it later in a diff or a public page. | [canary](docs/canary.md) |
| Agent file lint | Reviews agent rules and settings for risky permissions, personal data and conflicting rules. | [lint](docs/lint.md) |
| Sync across machines | Pull, merge and push notes between devices. Edits to different paragraphs merge cleanly. | [sync](docs/sync.md) |
| Signed leak receipts | A signed record that the guard ran over a pushed range. A teammate or CI can verify it. | [attest](docs/attest.md) |
| Context packs | Hands an agent only the notes that fit a task, within a token budget. | [pack](docs/pack.md) |
| AI tools and MCP | Adapters for Claude Code, Codex, Cursor, Copilot and dev containers. Any other agent reads the notes over MCP. | [adapters](docs/adapters.md), [compatibility](docs/compatibility.md), [mcp](docs/mcp.md) |
| Worktrees and monorepos | One layer across git worktrees, or one per package. | [worktrees](docs/worktrees.md) |
| Policy and `up` | One file describes the setup. `git incognito up` makes a fresh clone ready. | [policy](docs/policy.md) |
| Audit log | A hash-chained record of what agents read and wrote in your notes. Paths and sizes only. | [audit](docs/audit.md) |
| Encrypted spaces | Share a folder of notes with chosen teammates through the private remote, stored age-encrypted. MVP. | [spaces](docs/spaces.md) |
| Setup wizard | `git incognito setup` finds agent files for 27 tools, hides them, installs the guards and runs a first scan. | [wizard](docs/wizard.md) |
| CI backstop | `ci check` and the GitHub Action fail a PR that got past skipped hooks. It sees paths, words, secrets and canaries, not your notes. Starter files for GitHub, GitLab, Bitbucket and Azure, and SARIF output for code scanning. | [github-action](docs/github-action.md), [ci-backstop](docs/guides/ci-backstop.md) |
| Agent hook | `agent-hook` blocks a read of `.incognito/` in Claude Code, Codex, Cursor and Gemini CLI and points the agent at the MCP tools. | [ai-agents](docs/ai-agents.md) |
| Go and Node API | Call git-incognito from your own code. Experimental. | [sdk](docs/sdk.md) |
| Shadow check | `doctor` warns when your private `CLAUDE.local.md` hides the team `AGENTS.md`. | [adapters](docs/adapters.md) |

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/how-it-works-dark.svg"><img src="docs/assets/how-it-works-light.svg" alt="Four steps: write notes in a hidden .incognito folder, keep them out of git with the exclude file, sync to a private remote, restore on a new laptop. A leak guard stops private files before the public remote." width="860"></picture></p>

## Works with

<p align="center">
<a href="https://claude.com/claude-code"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/claude-code/default.svg" height="36" alt="Claude Code"></a>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/codex/dark.svg"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/codex/light.svg" height="36" alt="OpenAI Codex"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/cursor/dark.svg"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/cursor/light.svg" height="36" alt="Cursor"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/windsurf/dark.svg"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/windsurf/light.svg" height="36" alt="Windsurf"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/github-copilot/dark.svg"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/github-copilot/light.svg" height="36" alt="GitHub Copilot"></picture>&nbsp;&nbsp;&nbsp;
<picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/model-context-protocol/dark.svg"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/model-context-protocol/light.svg" height="36" alt="Model Context Protocol"></picture>
</p>

<p align="center"><sub>Experimental adapters</sub></p>

<p align="center">
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/continue/default.svg" height="32" alt="Continue"></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/zed/dark.svg"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/zed/light.svg" height="32" alt="Zed"></picture></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/cline/default.svg" height="32" alt="Cline"></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/roocode/default.svg" height="32" alt="Roo Code"></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/kilo-code/dark.svg"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/kilo-code/light.svg" height="32" alt="Kilo Code"></picture></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/junie/default.svg" height="32" alt="JetBrains Junie"></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/kiro/default.svg" height="32" alt="Kiro"></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/amazon-q/default.svg" height="32" alt="Amazon Q Developer"></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/visual-studio-code/default.svg" height="32" alt="VS Code"></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/development-containers/default.svg" height="32" alt="Dev Containers"></a>
</p>

<p align="center"><sub>Public-remote check for your notes remote</sub></p>

<p align="center">
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/github/default.svg" height="32" alt="GitHub"></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/gitlab/default.svg" height="32" alt="GitLab"></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/bitbucket/default.svg" height="32" alt="Bitbucket"></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/codeberg/default.svg" height="32" alt="Codeberg"></a>&nbsp;&nbsp;&nbsp;
<a href="docs/adapters.md"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/gitea/default.svg" height="32" alt="Gitea"></a>
</p>

<p align="center"><sub>Stable adapters: Claude Code, Codex, GitHub Copilot. Cursor, Windsurf, Continue, Cline, Roo Code, Zed, JetBrains Junie, Kilo Code, Augment (text only, icon requested), Amazon Q Developer and Kiro are experimental. Logos come from <a href="https://thesvg.org">thesvg</a> (release 4.1.7) and belong to their owners.</sub></p>

```sh
git incognito adapters apply --dry-run          # preview all stable adapters
git incognito mcp config --client claude        # also: cursor, generic
```

Details: [adapters](docs/adapters.md), [MCP server](docs/mcp.md).

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/glincker/git-incognito/main/install.sh | sh
```

<p align="center">
<a href="https://github.com/glincker/git-incognito"><img alt="Star on GitHub" src="https://img.shields.io/github/stars/glincker/git-incognito?style=social"></a>
<a href="https://github.com/glincker/git-incognito/releases"><img alt="downloads" src="https://img.shields.io/github/downloads/glincker/git-incognito/total?label=downloads&color=2ea043&style=for-the-badge"></a>
<a href="https://github.com/glincker/git-incognito/releases/latest"><img alt="latest release" src="https://img.shields.io/github/v/release/glincker/git-incognito?label=latest&color=ff6a3d&style=for-the-badge"></a>
<a href="https://glincker.github.io/git-incognito/"><img alt="try it in the browser" src="https://img.shields.io/badge/try-in%20your%20browser-1f2024?style=for-the-badge"></a>
</p>

| Method | Command | Live |
| --- | --- | --- |
| <img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/gnu-bash/default.svg" height="18" alt=""> Install script | `curl -fsSL https://raw.githubusercontent.com/glincker/git-incognito/main/install.sh \| sh` | [![latest release](https://img.shields.io/github/v/release/glincker/git-incognito?label=latest&color=2ea043&style=flat-square)](https://github.com/glincker/git-incognito/releases/latest) |
| <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/github/dark.svg"><img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/github/default.svg" height="18" alt=""></picture> Direct download | Linux, macOS (amd64, arm64) and Windows (zip) archives on the [releases page](https://github.com/glincker/git-incognito/releases) | [![total downloads](https://img.shields.io/github/downloads/glincker/git-incognito/total?label=downloads&color=2ea043&style=flat-square)](https://github.com/glincker/git-incognito/releases) |
| <img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/debian/default.svg" height="18" alt=""> Debian, Ubuntu | `sudo dpkg -i git-incognito_*.deb` | [![download deb](https://img.shields.io/badge/download-.deb-d70a53?logo=debian&logoColor=white&style=flat-square)](https://github.com/glincker/git-incognito/releases/latest) |
| <img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/fedora/default.svg" height="18" alt=""> Fedora, RHEL | `sudo rpm -i git-incognito_*.rpm` | [![download rpm](https://img.shields.io/badge/download-.rpm-294172?logo=fedora&logoColor=white&style=flat-square)](https://github.com/glincker/git-incognito/releases/latest) |
| <img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/homebrew/default.svg" height="18" alt=""> Homebrew | `brew install glincker/tap/git-incognito` | [![formula updated](https://img.shields.io/github/last-commit/glincker/homebrew-tap?path=Formula%2Fgit-incognito.rb&label=formula%20updated&color=fbb040&style=flat-square)](https://github.com/glincker/homebrew-tap) |
| <img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/windows/default.svg" height="18" alt=""> Scoop <sub>experimental</sub> | `scoop bucket add glincker https://github.com/glincker/homebrew-tap` then `scoop install git-incognito` | [![manifest updated](https://img.shields.io/github/last-commit/glincker/homebrew-tap?path=bucket%2Fgit-incognito.json&label=manifest%20updated&color=4fb3d9&style=flat-square)](https://github.com/glincker/homebrew-tap) |
| <img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/npm/default.svg" height="18" alt=""> npm | `npm i -g git-incognito` or `npx git-incognito` | [![npm version](https://img.shields.io/npm/v/git-incognito?logo=npm&color=cb3837&style=flat-square)](https://www.npmjs.com/package/git-incognito) |
| <img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/pnpm/default.svg" height="18" alt=""> pnpm | `pnpm add -g git-incognito` | [![live via npm](https://img.shields.io/badge/live-via%20npm-2ea043?style=flat-square)](https://www.npmjs.com/package/git-incognito) |
| <img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/yarn/default.svg" height="18" alt=""> Yarn | `yarn global add git-incognito` | [![live via npm](https://img.shields.io/badge/live-via%20npm-2ea043?style=flat-square)](https://www.npmjs.com/package/git-incognito) |
| <img src="https://raw.githubusercontent.com/glincker/thesvg/thesvg@4.1.7/public/icons/bun/default.svg" height="18" alt=""> Bun | `bun add -g git-incognito` | [![live via npm](https://img.shields.io/badge/live-via%20npm-2ea043?style=flat-square)](https://www.npmjs.com/package/git-incognito) |

Update: `git incognito upgrade` for the script install (`--check` only reports). For npm, pnpm, Yarn and Bun installs it detects the manager and points you to it.

Release files are signed. See [verify a download](docs/releasing.md#verify-a-download) for `cosign` and `gh attestation verify`.

Needs git 2.42 or newer. The npm package ships the prebuilt binary through per-platform packages, with no install scripts and no Go. Do not install it with `--omit=optional`, or the binary is skipped. The script installs into `~/.local/bin`, checks the sha256 and uses sudo only with `--sudo`. Windows is beta, see Known gaps. The old name `git-incognitor` still works. More: [docs/commands.md](docs/commands.md), [docs/releasing.md](docs/releasing.md).

## How it stays safe

- It never writes a tracked file. Hiding uses `.git/info/exclude`, not `.gitignore`.
- It never force-pushes, never deletes branches and refuses a notes remote that matches a project remote.
- The leak guard blocks private paths, words and note copies at commit and push. See [docs/guard.md](docs/guard.md).
- Notes are plain text on your private remote, except inside an [encrypted space](docs/spaces.md). It is not a secrets manager. Keep secrets out of notes. `--no-verify` skips local hooks.
- What it protects and what it does not: [docs/threat-model.md](docs/threat-model.md).

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/before-after-dark.svg"><img src="docs/assets/before-after-light.svg" alt="Without git-incognito: noisy gitignore edits, one wrong git add, lost with the laptop. With it: hidden from git, leaks blocked, backed up privately." width="640"></picture></p>

## FAQ

**Does it change tracked files?** No. It writes `.git/info/exclude` and untracked files only.

**Why not `.gitignore`?** `.gitignore` is tracked, so your team sees the change. `.git/info/exclude` is local.

**What if I clone the project fresh?** Run `git incognito restore --remote <private-url>`, then `link` in the new clone.

**Can two machines edit the same notes?** Yes. `sync` pulls and merges by paragraph block. Two edits inside one paragraph conflict and `sync` exits 2 until you resolve it. See [docs/sync.md](docs/sync.md).

More answers: [docs/faq.md](docs/faq.md).

## What is next

Open work, in the order I expect to do it. Nothing here is released until the changelog says so.

- A first look at any repo: `git incognito scan` checks agent files and history for secrets with no setup. In review.
- Per-machine agent settings stay private by default. In review.
- A VS Code helper that hides the notes repo from Source Control for you. The setting is [documented](docs/editors.md).
- More editors and Git clients checked by hand. Most rows in [docs/editors.md](docs/editors.md) are from docs only.
- Sharing part of the private layer with chosen people. Not started, and the hardest one.

Ideas and bug reports are welcome in Discussions and Issues.

## Known gaps

- Windows is beta. The short test suite passes in CI on Windows (amd64). Tests that need symlinks or unix file modes are skipped there, and arm64 is untested.
- Encrypted spaces are an MVP, with no forward secrecy. See [docs/spaces.md](docs/spaces.md).
- External plugins are not implemented.
- The guard is a heuristic. Paraphrased notes get through. See [docs/threat-model.md](docs/threat-model.md).

## Contributing

```sh
go vet ./... && go test ./...
```

Tests use temp directories and local bare remotes only. Open an issue before a large change. Design notes: [docs/architecture.md](docs/architecture.md), [docs/v0-spec.md](docs/v0-spec.md).

## License

[MIT](LICENSE), copyright GLINCKER.

If this saves you from one leaked note, a star on the repo helps other people find it.
