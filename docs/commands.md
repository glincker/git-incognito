# Commands

All commands accept `--json`. Exit codes: 0 ok, 1 error, 2 unsafe state that needs a human.

| Command | What it does |
| --- | --- |
| `init --remote <url>` | Create the store, push a seed `main`, write the registry. |
| `link [--guard] [--store dedicated --remote <url>]` | Create the project branch and worktree, write exclude entries and the `CLAUDE.local.md` pointer, register the project. |
| `adopt [--dry-run] <folder>` | Move an existing folder into the notes, push, then remove the original. `.incognitoignore` keeps paths where they are. |
| `adopt --tools [--apply]` | Plan moving untracked tool files into the notes layout: `.cursor/rules`, `.clinerules`, `.roo/rules`, `.continue/rules`, `.claude/rules` to `rules/`, `.claude/commands` to `prompts/`, `.claude/skills/<name>` to `skills/<name>`. Plan only until `--apply`. Tracked files are skipped, a conflict or a symlink out of the project exits 2. Then run `adapters apply --tool <id>`. |
| `sync [--all] [--quiet] [--force] [--pull=false] [--resolve]` | Pull, merge, commit and push notes. No-op when clean. Never force-pushes. See [sync.md](sync.md). |
| `pull [--all] [--dry-run]` | Fetch and merge notes from your private remote with a block-level three-way merge. See [sync.md](sync.md). |
| `demo [--keep]` | Build a throwaway project, link it, stage a leak and show the guard block it, then clean up. No network. See [demo.md](demo.md). |
| `restore [--all] [--remote <url>]` | Recreate the store, worktrees, exclude entries and pointers. |
| `status [--all]` | Per project: linked, dirty, ahead, last sync. |
| `doctor` | Check excludes, tracked notes, remote collisions and registry health. Warns on `agents-shadowed` and `override-shadows`, see [adapters.md](adapters.md#when-agent-files-hide-each-other). |
| `doctor --fix [--dry-run]` | Repair the guard index, guard hooks, excludes and stale journal or lock files, with backups. See [doctor.md](doctor.md). |
| `unlink [--force]` | Remove the worktree and exclude entries, keep the branch. |
| `link [--scope <folder>] [--name <n>]` | Give a monorepo package its own private layer, see [worktrees.md](worktrees.md). |
| `guard check [--staged \| --range base..head \| --stdin [--kind text\|commit-msg\|pr-body\|command]] [--sarif file]` | Scan changes or text for leaks, see [guard.md](guard.md). |
| `guard index [--keyed] [--rekey]` | Rebuild the fingerprint index. |
| `guard install [--bin <path>] [--airlock [--print] [--settings <file>]]` | Install the git hooks, or the Claude Code airlock hook. See [airlock.md](airlock.md). |
| `guard block`, `guard words` | List, add or remove blocked globs and words. |
| `guard airlock` | Hook entry point: reads a tool call as JSON on stdin and exits 2 on a leak. See [airlock.md](airlock.md). |
| `guard baseline [--range a..b] [--prune] [--list] [--clear]` | Accept today's findings so only new ones block, see [guard.md](guard.md#accept-a-known-match). |
| `scan [path]` | First look at any repo, no setup. Finds secrets in agent files and their history, says if each is tracked and pushed, prints next steps. Read only. See [guard-scan.md](guard-scan.md#first-look-at-any-repo). |
| `guard scan [--agent-files] [--history] [--staged] [--paths a,b]` | Find secrets in agent config files and their history, see [guard-scan.md](guard-scan.md). |
| `canary plant [--file <note>]`, `list`, `check [--stdin \| --range base..head \| --staged \| <path...>]`, `watch --url <https url> [--once]`, `remove <token>` | Marker lines in notes, see [canary.md](canary.md). |
| `audit log [--since 24h] [--actor X]`, `verify [--anchor <hash>]`, `export --format csv\|json`, `record --actor X --action read --path P` | Hash-chained log of agent reads and writes, see [audit.md](audit.md). |
| `migrate --check\|--apply` | Report or upgrade the on-disk format of the registry, space manifests and more, see [migrations.md](migrations.md). |
| `space keygen`, `create <name> [--recipient <key>]...`, `add\|rm <name> <key>`, `seal <name>`, `open <name> [--identity <file>]`, `list`, `doctor` | Encrypted team folders inside the notes. See [spaces.md](spaces.md). |
| `bench guard [--seed n] [--sweep] [--out f] [--check-baseline f] [--write-baseline f]` | Measure guard recall and false positives, see [bench.md](bench.md). |
| `pack "<task>" [--budget n] [--explain] [--format md\|json]`, `pack from-diff [--range base..head \| --staged]`, `pack eval --fixtures <dir>` | Context packs from your notes, see [pack.md](pack.md). |
| `policy lint`, `policy explain`, `policy digest` | Check, explain and fingerprint the policy file, see [policy.md](policy.md). |
| `up [--dry-run] [--remote <url>]` | Make this clone ready from the policy, see [policy.md](policy.md). |
| `worktree link [--all] [--from <path>] [--quiet]`, `worktree status`, `worktree unlink [--all]`, `worktree hook install\|uninstall` | One layer across git worktrees, see [worktrees.md](worktrees.md). |
| `adapters list`, `apply [--tool id] [--dry-run] [--keep-agents-md=false]`, `status`, `remove`, `layout`, `validate <file.toml>`, `schema` | Expose prompts, skills and rules to AI tools, see [adapters.md](adapters.md). |
| `lint [--paths ...] [--format text\|json\|sarif] [--severity warn\|error]` | Review agent instruction and settings files for risky or conflicting content, see [lint.md](lint.md). |
| `attest create [--range] [--key]`, `verify [--range] [--allowed-signers]`, `publish --remote <name>` | Signed leak receipts, see [attest.md](attest.md). |
| `off [--force]`, `on` | Hide and restore the tool links to your private layer, see [toggle.md](toggle.md). |
| `init --scan [--apply]` | Find private-looking files in a repo and adopt the untracked ones, see [toggle.md](toggle.md). |
| `editor vscode [--workspace\|--user] [--apply]` | Hide the notes folder from VS Code Source Control by setting `git.repositoryScanIgnoredFolders`. Plans first, writes only with `--apply`, see [editors.md](editors.md). |
| `setup [--yes] [--dry-run]` (or `init --wizard`) | Detect agent files for 27 tools, hide them, install the guards and run a first scan, see [wizard.md](wizard.md). |
| `mcp serve`, `mcp config` | MCP server and client config, see [mcp.md](mcp.md). |
| `agent-snippet`, `agent-hook [--agent claude\|codex\|cursor\|gemini] [--print-config agent]` | Agent instruction snippet and a hook for Claude Code, Codex, Cursor and Gemini CLI that blocks reads of private notes, see [ai-agents.md](ai-agents.md). |
| `upgrade [--check]` | Replace the binary with the latest release. `--check` only reports and points you to your package manager for Homebrew, Scoop, deb or rpm installs. See [Upgrade and npm installs](#upgrade-and-npm-installs). |
| `hooks install [--claude] [--launchd] [--print]` | Opt in to a Claude Code Stop hook and a launchd timer running `sync --quiet`. |
| `hooks snippet <lefthook\|husky\|pre-commit>` | Print a config snippet that runs the guard from a hook manager, see [hooks-managers.md](hooks-managers.md). |
| `ci init [--provider github\|gitlab\|bitbucket\|azure] [--write] [--tag vX.Y.Z]` | Print or create a CI file that runs the guard on PRs and pushes. |
| `ci check --range base..head [--policy file] [--sarif file]` | Server-side check without notes: paths, block words, secrets and canary markers. See [ci-backstop.md](guides/ci-backstop.md) and [github-action.md](github-action.md). |
| `completion <bash\|zsh\|fish\|powershell>` | Print a shell completion script, see [Shell completion](integrations.md#shell-completion). |
| `version` | Print the version. Also `--version` and `-v`. |
| `help` | Print the usage and the command list. Also `-h` and `--help`. |

## Getting help

Git intercepts `git incognito --help` and looks for a man page, so it prints "No manual entry". These forms work:

| Form | Works |
| --- | --- |
| `git incognito help` | yes |
| `git incognito -h` | yes |
| `git-incognito --help` | yes |
| `git incognito --help` | no, git handles it |

`git incognito --version` also reaches the binary. Both `help` and `version` exit 0. An unknown command or flag prints the usage to stderr and exits 1.

## How the store works

`.incognito/` is a git worktree of a private store, so it has history, branches and a remote of its own. The public repo never learns about it, because `.git/info/exclude` hides it.

1. `link` creates the project branch and worktree and writes the exclude entries.
2. `adopt` moves a folder you already have into the notes. It removes the original only after a verified push.
3. `sync` commits and pushes the notes to your private remote.
4. `restore` rebuilds the store, worktrees and excludes on a new machine.

## Store modes

`link --store` takes one of two values.

- `central` (default): one private repo, one orphan branch per project, a registry on `main`. Pick it when you have many projects and want one remote to back up.
- `dedicated`: a separate private repo for one project (`--remote <url>`). Pick it when a client or team needs its own access boundary.

## Install details

The install script puts the binary in `~/.local/bin` (set `INSTALL_DIR` to change it), checks the sha256, never uses sudo unless you pass `--sudo`, and supports `--version`, `--dry-run` and `--uninstall`. For a manual install, download the archive for your platform from the releases page, verify it and put `git-incognito` on your `PATH`. Contributors can use `go install github.com/glincker/git-incognito/cmd/git-incognito@latest`.

## Upgrade and npm installs

`upgrade` never overwrites a binary that a package manager owns. When the resolved executable path (symlinks followed) is inside a `node_modules` directory, or a pnpm, yarn or bun global store, it exits with code 2 and tells you to update with that manager: `npm update -g git-incognito`, `pnpm update -g git-incognito`, `yarn global upgrade git-incognito` or `bun update -g git-incognito`. With `--json` the error object keeps its usual `ok`, `error` and `code` fields and adds `manager` (`npm`, `pnpm`, `yarn` or `bun`).
