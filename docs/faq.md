# FAQ and safety rules

## Safety rules

1. It never writes to a tracked project file, only `.git/info/exclude` and untracked files.
2. It never force-pushes and never deletes branches.
3. It refuses a notes remote that matches any remote of the project.
4. `adopt` removes the original folder only after a verified push.
5. Symlinks that point out of the project are not followed.
6. `restore` never replaces a missing project branch with an empty one.

Notes are not encrypted, except inside an [encrypted space](spaces.md), so keep secrets out of notes. For what is and is not covered, see the [threat model](threat-model.md).

## FAQ

**How do I install it today?** Use the install script, a direct download, the `.deb` or the `.rpm`. Or use npm, pnpm, Yarn or Bun. Homebrew and Scoop are not live yet (they wait for a tap token). The [README](../README.md#install) has the table.

**Does it change tracked files?** No. It writes `.git/info/exclude` and untracked files only.

**Why not a `.gitignore` entry?** `.gitignore` is tracked, so your team sees the change. `.git/info/exclude` is local.

**Why not a submodule or nested repo?** The project records no gitlink and no `.gitmodules` entry, and one store can serve many projects.

**What if I clone the project fresh?** Run `git incognito restore --remote <private-url>`, then `link` in the new clone.

**Can two machines edit the same notes?** Yes. `sync` pulls and merges by paragraph block, then pushes. Two edits inside one paragraph conflict and need a manual fix, see [sync](sync.md).

**Does it work with worktrees and monorepos?** The project root comes from `git rev-parse --show-toplevel`. Linked worktrees and monorepo subfolders get their own link commands, see [worktrees](worktrees.md).

**What about secrets?** Notes are not encrypted outside a space. `doctor` warns about `.env`-like filenames. The guard blocks your own words and note copies. To find secret formats in agent files, run `guard scan`.

**Can someone skip the guard?** Yes, with `git commit --no-verify`. Treat the guard as a safety net, not access control.
