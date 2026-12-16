# FAQ and safety rules

## Safety rules

1. It never writes to a tracked project file, only `.git/info/exclude` and untracked files.
2. It never force-pushes and never deletes branches.
3. It refuses a notes remote that matches any remote of the project.
4. `adopt` removes the original folder only after a verified push.
5. Symlinks that point out of the project are not followed.
6. `restore` never replaces a missing project branch with an empty one.

The tool does not encrypt content, so keep secrets out of notes.

## FAQ

**How do I install it today?** Use the install script, a direct download, the `.deb` or the `.rpm`. They work with v0.4.0. Homebrew, Scoop and npm are not live yet. The [README](../README.md#install) has the table.

**Does it change tracked files?** No. It writes `.git/info/exclude` and untracked files only.

**Why not a `.gitignore` entry?** `.gitignore` is tracked, so your team sees the change. `.git/info/exclude` is local.

**Why not a submodule or nested repo?** The project records no gitlink and no `.gitmodules` entry, and one store can serve many projects.

**What if I clone the project fresh?** Run `git incognito restore --remote <private-url>`, then `link` in the new clone.

**Can two machines edit the same notes?** `sync` pushes and `restore` rebuilds. Merging edits made on two devices is not implemented.

**Does it work with worktrees and monorepos?** The project root comes from `git rev-parse --show-toplevel`. Linked worktrees and monorepo subfolders get their own link commands, see [worktrees](worktrees.md).

**What about secrets?** The tool does not encrypt content. `doctor` warns about `.env`-like filenames, and the guard blocks your own words and note copies, not secret formats in general.

**Can someone skip the guard?** Yes, with `git commit --no-verify`. Treat the guard as a safety net, not access control.
