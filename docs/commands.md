# Commands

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
| `guard check`, `index`, `install`, `block`, `words` | Leak guard, see [guard.md](guard.md). |
| `adapters list`, `apply`, `status`, `remove`, `layout` | Expose prompts, skills and rules to AI tools, see [adapters.md](adapters.md). |
| `mcp serve`, `mcp config` | MCP server and client config, see [mcp.md](mcp.md). |
| `upgrade [--check]` | Replace the binary with the latest release. `--check` only reports and points you to your package manager for Homebrew, Scoop, deb or rpm installs. See [Upgrade and npm installs](#upgrade-and-npm-installs). |
| `hooks install [--claude] [--launchd] [--print]` | Opt in to a Claude Code Stop hook and a launchd timer running `sync --quiet`. |
| `version` | Print the version. |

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
