# Guide: consultant with client repos

You work in several client repos. Each client's notes must stay apart from the others, and you may need to hand one client's notes over without exposing the rest.

## One dedicated store per client

By default every project shares one private remote, on its own branch. For clients, use a dedicated store instead:

```console
$ cd ~/work/client-a/app
$ git incognito link --guard --store dedicated --remote git@example.com:you/client-a-notes.git
```

The commands are the same. Only the remote differs, so you can give a client or a colleague access to that one repo.

## Keep clients apart

```console
$ cd ~/work/client-b/api
$ git incognito link --guard --store dedicated --remote git@example.com:you/client-b-notes.git
```

Check the whole machine at once:

```console
$ git incognito status --all
$ git incognito doctor
```

`doctor` checks excludes, tracked notes, remote collisions and registry health.

## Sync everything

```console
$ git incognito sync --all --quiet
```

`hooks install --launchd` can run this on a timer on macOS, and `hooks install --claude` adds a Claude Code Stop hook. Both are opt in, and `--print` shows what would be written first.

## Hand over at the end of an engagement

```console
$ git incognito unlink
```

`unlink` removes the worktree and exclude entries and keeps the branch, so the dedicated repo still holds the history. Give the client that repo or archive it.

## Limits

- Access control belongs to your git host. git-incognito only keeps the stores separate.
- Nothing is encrypted, so do not store client secrets in notes.
- The guard blocks your own words and note copies. Add each client's sensitive terms with `guard words add`.
- Windows is untested.

See also [commands](../commands.md) and [leak guard](../guard.md).
