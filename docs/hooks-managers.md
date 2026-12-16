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
