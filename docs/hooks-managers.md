# Hook managers

`git incognito link --guard` writes the guard into `.git/hooks`. If your team uses lefthook, husky or the pre-commit framework, those tools own the hooks. Print a ready snippet and add it to the manager's config:

```sh
git incognito hooks snippet lefthook
git incognito hooks snippet husky
git incognito hooks snippet pre-commit
```

Each snippet calls the same commands as the installed hooks: `guard check --staged` on commit and `guard check --range <remote sha>..<local sha>` on push. The binary `git-incognito` must be on `PATH` for everyone who commits.

| Manager | Put it in |
| --- | --- |
| lefthook | `lefthook.yml` |
| husky | `.husky/pre-commit` and `.husky/pre-push` (the snippet marks both files) |
| pre-commit | `.pre-commit-config.yaml` |

The guard reads your notes from the machine, so the content checks need the project linked there. On a machine without them only the built-in path and block word rules apply. For a server-side net, see the [CI backstop](guides/ci-backstop.md).

The snippets are tested: the YAML parses and the shell passes `sh -n`.

## What the installer does with existing hooks

`link --guard`, `up` and the wizard look at the hooks folder before they write. Nothing you already have is replaced.

- A shell hook (lefthook, husky v4 to v8 copies in `.git/hooks`, git-lfs, your own script) keeps its code. Our block goes right after the shebang, and the original lines run after it.
- A hook in another language (the pre-commit framework is Python) is moved to `pre-commit.gi-orig`. The hook file becomes a small shell wrapper that runs the guard, then `exec`s the original with the same arguments and stdin. If the manager rewrites the hook later, run the install again and the new copy is moved aside the same way.
- On `pre-push` git feeds the ref lines on stdin. The guard reads a copy, then hands the same stdin to the next hook, so git-lfs uploads still work.
- `post-checkout` (worktree links) gets the same treatment.

Rerunning is safe: one block per hook, never duplicated. The Go function `project.RemoveGuard` takes our block out again and puts a moved-aside original back.

### core.hooksPath inside the repo

The hook holds this machine's binary path and home path. If `core.hooksPath` points at a folder git would commit, that would leak the path to everyone. The installer refuses and says why:

```text
core.hooksPath points at a folder that is tracked or not ignored (.husky): the guard hook holds this machine's paths and would be committed. Use `git incognito hooks snippet husky` to add the check to the manager's config instead
```

A folder counts as exposed when it has tracked files, or when git does not ignore it. Husky v9 uses `.husky/_`, which ships its own `.gitignore` with `*`. That one is allowed, with a warning, because `npm install` rewrites it. A `core.hooksPath` outside the project (a shared global folder) is allowed with a warning, since the guard would then run for every repo that uses it.

Limits: warnings are returned by `project.InstallGuardReport` and not printed by the CLI yet. A wrapped hook sees its own name as `pre-commit.gi-orig` in `$0`, which matters only for scripts that read their file name.
