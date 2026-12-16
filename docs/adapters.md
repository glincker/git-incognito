# AI tool adapters

Keep prompts, skills and rules once in the private notes and expose them to each tool. Adapters create untracked, git-excluded links or generated files. They never write a file your project already tracks.

## Notes layout

```text
.incognito/prompts/          reusable prompts, one markdown file each
.incognito/skills/<name>/    one folder per skill, SKILL.md is the entry point
.incognito/rules/            standing rules, one markdown file each
.incognito/agents/           reserved for adapters that need them
```

`git incognito adapters layout` prints this table.

## Built-in adapters

| Id | Status | Target |
| --- | --- | --- |
| `claude` | stable | `.claude/skills/<name>`, `.claude/commands/<file>`, `.claude/rules/<file>` (links), plus a block in `CLAUDE.local.md` |
| `codex` | stable | `AGENTS.override.md`, merged from rules, capped at 32 KiB |
| `cursor` | stable | `.cursor/rules/<name>.mdc` with `alwaysApply: true` frontmatter |
| `copilot` | stable | `.github/copilot-instructions.md`, merged from rules |
| `windsurf` | experimental | `.windsurf/rules/<file>` (links) |

## Commands

```sh
git incognito adapters list                       # ids, status, origin
git incognito adapters apply [--tool id] [--dry-run]
git incognito adapters status
git incognito adapters remove [--tool id]
```

Without `--tool`, only stable adapters are used. Experimental ones need `--tool windsurf`. Applied items are recorded in a manifest under `~/.incognito/state`, so `remove` only removes what apply created. User adapters live in `~/.incognito/adapters/*.toml` and replace a built-in with the same id.

## Environment variables

Adapters read none. The home directory follows `GITINCOGNITOR_HOME` like every other command.

## Safety notes

- Apply refuses a target that is tracked, already exists unmanaged, or sits below a symlinked parent.
- Merged files carry a header telling you to edit the notes, not the generated file.
- `--dry-run` prints the plan and writes nothing. Use `--json` for machine output.

## Limits

- Codex: `AGENTS.override.md` takes precedence over `AGENTS.md` in the same directory, so while it exists Codex skips a shared `AGENTS.md` at the project root. The file is capped at 32 KiB (32768 bytes), and apply fails with exit code 2 if the merged rules are larger.
- Cursor: the docs host redirected during development, so verify the `.mdc` rules location against the current Cursor docs.
- Copilot: if your team tracks `.github/copilot-instructions.md`, apply refuses and leaves it alone.
- Windsurf: current docs name `.devin/rules` as primary and `.windsurf/rules` as imported legacy, hence experimental.
- Windows is untested (symlinks need extra setup there).
