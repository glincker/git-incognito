# Guide: open source contributor

You patch a public project. You keep reproduction steps, draft replies and half-formed plans next to the code, and none of it should reach a pull request.

## Link your clone

```console
$ git clone git@example.com:upstream/project.git && cd project
$ git incognito init --remote git@example.com:you/private-notes.git   # once per machine
$ git incognito link --guard
```

Your fork and your private remote stay separate. The tool refuses a notes remote that equals any remote of the project, so you cannot point the notes at the fork by accident.

## Keep notes while you work

```console
$ mkdir -p .incognito/notes
$ $EDITOR .incognito/notes/issue-123.md
$ git incognito sync
```

Because `.incognito/` is excluded locally, `git add .` and `git commit -a` never see it.

## Check before you push a branch

```console
$ git incognito guard check
```

The hooks run this on commit and push. It blocks private paths, your block words and copies of your notes found in the changes you commit or push. Add words you never want public:

```console
$ git incognito guard words add <word>
```

The exact subcommands are in the [guard doc](../guard.md).

## A new machine or a fresh clone

```console
$ git incognito restore --remote git@example.com:you/private-notes.git
$ git incognito link
```

## Limits

- The guard looks for copies of notes you have already written. It does not detect secrets in general.
- `--no-verify` skips local hooks. Review your diff before you open the pull request.
- Merging notes edited on two machines is not implemented.
- The old tool name `git-incognitor` still works as an alias.

See also [commands](../commands.md) and [FAQ](../faq.md).
