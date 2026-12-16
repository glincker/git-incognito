# Guide: a company or team repo

You work in a repo your team shares. You want your own `CLAUDE.md`, agent rules, skills, prompts and plans beside the code, but the repo is not yours to add them to.

## Set up once per machine

```console
$ git incognito init --remote git@example.com:you/private-notes.git
```

The remote must be one only you can reach. It is refused if it matches a remote of the project.

## Link each project

```console
$ git clone git@example.com:team/app.git && cd app
$ git incognito link --guard
linked app -> /home/you/work/app/.incognito
```

`link` creates `.incognito/`, hides it through `.git/info/exclude` and installs the pre-commit and pre-push guards. No tracked file changes, so `git status` stays clean.

## Move your files in

```console
$ git incognito adopt rules
$ git incognito adopt notes
```

`adopt` moves the folder into `.incognito/`, pushes, and removes the original only after the push is verified. Use `--dry-run` first if you are unsure. Paths listed in `.incognitoignore` stay where they are.

## Daily use

```console
$ git incognito sync      # commit and push your notes
$ git incognito status    # linked, dirty, ahead, last sync
$ git incognito adapters apply --tool claude
```

Adapters write untracked, git-excluded files so your AI tool finds your rules. See [adapters](../adapters.md).

## Limits

- The guard is a safety net, not access control. `git commit --no-verify` skips it.
- Nothing is encrypted. Keep secrets out of notes.
- Two machines can push the same notes, but merging edits from both is not implemented.
- Linked worktrees and monorepo subfolders have no tests yet.
- Windows is untested.

More: [leak guard](../guard.md), [FAQ](../faq.md).
