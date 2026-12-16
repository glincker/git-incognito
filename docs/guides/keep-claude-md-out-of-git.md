# Keep CLAUDE.md out of git

Move your agent instruction files, such as `CLAUDE.md` and `AGENTS.md`, into a private layer. Your tool still reads them, and the team repo never sees them.

## 1. Set up once

```sh
git incognito init --remote git@example.com:you/private-notes.git
git incognito link --guard
```

`link` creates `.incognito/`, hides it through `.git/info/exclude` and installs the guard hooks. It writes no tracked file.

## 2. Move the file into the notes

`adopt` moves folders, not single files. Put the file in a `rules/` folder first.

```sh
mkdir rules && mv CLAUDE.md rules/my-rules.md
git incognito adopt rules
```

`adopt` pushes first and removes the original only after the push is verified. Add `--dry-run` to preview.

## 3. Let your tool find it

```sh
git incognito adapters apply --tool claude
```

This writes untracked files such as `.claude/rules/my-rules.md` and a block in `CLAUDE.local.md`. For Codex, Cursor or Copilot, pass `--tool codex`, `cursor` or `copilot`.

## 4. Check git sees nothing

```sh
git status --short     # prints nothing
git incognito doctor
```

## If the team tracks AGENTS.md

Claude Code reads `AGENTS.md` only when no `CLAUDE.md`, `.claude/CLAUDE.md` or `CLAUDE.local.md` exists. Your private `CLAUDE.local.md` would hide it. When the repo tracks an `AGENTS.md`, `adapters apply --tool claude` adds an `@AGENTS.md` line to keep it loading. `doctor` warns when a file hides another. Details: [adapters](../adapters.md#when-agent-files-hide-each-other).

## Limits

- The guard is a safety net. `git commit --no-verify` skips it.
- Nothing is encrypted. Use a remote only you can reach.
- A file the team already tracks cannot be hidden by this tool.
