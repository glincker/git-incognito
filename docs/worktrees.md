# Worktrees and monorepos

One private layer per repo works in every git worktree. A package folder in a monorepo can have its own layer too.

## How it works

- The notes branch is checked out once, in the primary worktree (`.incognito/`).
- A linked worktree gets a symlink named `.incognito` that points to that folder.
- There is one checkout of the notes branch, so there is one writer. Syncing from any worktree commits the same files.
- Exclude entries go to the shared `info/exclude` in the common git dir, once, for all worktrees.
- If the repo tracks `AGENTS.md`, the pointer in `CLAUDE.local.md` also holds an `@AGENTS.md` line, so Claude Code keeps loading it.
- Guard hooks go to the hooks folder git reads (`core.hooksPath` or the common hooks dir).

`git incognito worktree link` refuses to replace a real `.incognito` folder or a link that points elsewhere. It exits with code 2 and touches nothing.

## New worktree

```sh
git worktree add ../app-fix -b fix
cd ../app-fix
git incognito worktree link
```

Link every worktree of the repo at once, from anywhere:

```sh
git incognito worktree link --all
git incognito worktree status
```

`status` shows each worktree with its branch, whether the layer is linked, and whether the worktree is dirty. Use `--from <path>` if the notes live in a different checkout than the primary one.

To undo, run `git incognito worktree unlink` (add `--all` for every worktree). It removes only links, never notes.

### Do it automatically

```sh
git incognito worktree hook install
```

This adds a marked block to `post-checkout`. It runs `worktree link` when a new worktree is created. Other lines in your hook stay as they are. Remove it with `worktree hook uninstall`.

## Monorepo package

By default, `link` from any subfolder puts the layer at the repo root. To give a package its own layer:

```sh
git incognito link --scope packages/api
```

The layer lives in `packages/api/.incognito` on branch `proj/<repo>-packages-api`. The registry records the folder as `scope`.

| Use | When |
| --- | --- |
| Root layer | One team, shared rules and plans for the whole repo |
| Scoped layer | A package has its own owner, rules or private plans |

Commands run from inside a package use that package's layer. Anywhere else they use the root layer. Linked worktrees get scoped layers from `worktree link` too.

## CI checkout

CI does not need the layer. A fresh clone has no `.incognito/`, and the guard hooks only run where you installed them. If a build needs the notes, set up the store with `git incognito init --remote <url>`, then run `git incognito restore` in the clone.

## Limits

- `unlink` and `adopt` run in the primary worktree only. Linked worktrees refuse them.
- If `core.hooksPath` is a relative path, each worktree has its own hooks folder. Run `guard install` in each one.
- Two syncs at the same moment from two worktrees touch the same notes folder. Run them one after another.
- Files that `adapters apply` writes live in the worktree where you ran it. Run it in each worktree you use.
- Not tested: several machines sharing one repo path. Windows is beta (symlinks need extra rights there).
