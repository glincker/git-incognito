# Share agent rules with a team

Today a private layer is yours alone. This page shows what works now and what is planned.

## What works today

Rules that the whole team should follow belong in the shared repo. Commit them as usual, for example in `AGENTS.md`. git-incognito does not touch tracked files.

Your own additions stay private:

```sh
git incognito link --guard
git incognito adopt rules
git incognito adapters apply --tool claude
```

Your private `CLAUDE.local.md` sits beside the team's `AGENTS.md`. When the repo tracks an `AGENTS.md`, apply adds an `@AGENTS.md` line so Claude Code loads both. Check with `git incognito doctor`.

## Share a private layer by hand

You can give someone read access to your private remote. They run:

```sh
git incognito init --remote <your-private-remote>
git incognito restore
```

They get a copy of your notes. Writes from two people are not merged, so treat it as read-only for them.

For a client or a small group, use a dedicated store with its own access list:

```sh
git incognito link --store dedicated --remote git@example.com:you/client-notes.git
```

## Keep a shared setup in sync

A policy file in `.incognito/incognito.toml` describes the setup: which folders to adopt, which adapters to enable, which guard words to block. Another clone runs `git incognito up` to apply it. See [policy](../policy.md).

## What is planned

Not built yet:

- Pull and merge across devices, so two machines can edit the same notes.
- Encrypted team spaces for sharing a private layer with chosen people.
- A lint for agent files.

Until then, share rules through the tracked repo and keep personal ones private.
