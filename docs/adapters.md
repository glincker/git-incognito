# AI tool adapters

Write prompts, skills and rules once in the private notes. Adapters expose them to each tool through untracked, git-excluded links or generated files, and never overwrite a file your project tracks.

## Notes layout

```text
.incognito/prompts/          reusable prompts, one markdown file each
.incognito/skills/<name>/    one folder per skill, SKILL.md is the entry point
.incognito/rules/            standing rules, one markdown file each
.incognito/agents/           reserved for adapters that need them
.incognito/devcontainer/<name>/  one dev container configuration per folder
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
| `devcontainer` | experimental | `.devcontainer/<name>/` (links), one extra configuration per folder |
| `continue` | experimental | `.continue/rules/<file>` (links) |
| `cline` | experimental | `.clinerules/<file>` (links) |
| `roo` | experimental | `.roo/rules/<file>` (links) |
| `zed` | experimental | `.rules`, merged from rules |

## Commands

```sh
git incognito adapters list                       # ids, status, origin
git incognito adapters apply [--tool id] [--dry-run] [--keep-agents-md=false]
git incognito adapters status
git incognito adapters remove [--tool id]
```

Without `--tool`, only stable adapters are used. Experimental ones need `--tool`, for example `--tool windsurf`. Applied items are recorded in a manifest under `~/.incognito/state`, so `remove` only removes what apply created. User adapters live in `~/.incognito/adapters/*.toml` and replace a built-in with the same id.

## When agent files hide each other

Claude Code reads `AGENTS.md` only when no `CLAUDE.md`, `.claude/CLAUDE.md` or `CLAUDE.local.md` exists. Add a private `CLAUDE.local.md` (the link step creates one) and your team's `AGENTS.md` stops loading.

Two fixes:

- Import it. A line `@AGENTS.md` in `CLAUDE.local.md` makes Claude Code load both files. If the repo tracks an `AGENTS.md`, `adapters apply --tool claude` adds this line inside its managed block. Turn it off with `adapters apply --tool claude --keep-agents-md=false`.
- Change the setting. Set `instructionFiles` to `claude-md-and-agents-md` for `cc-plugin-agents-md@builtin` under `pluginConfigs` in your Claude Code user settings.

Find the problem with `git incognito doctor`:

| Check | Warns when |
| --- | --- |
| `agents-shadowed` | `AGENTS.md` sits next to a Claude memory file that does not import it, from the project folder up to the repo root |
| `override-shadows` | a generated `AGENTS.override.md` hides a tracked `AGENTS.md` from Codex |

`adapters status` shows the same warnings under `shadowing` in its JSON. Doctor reads your user settings file to see if the both-files mode is on. It never writes it.

Limits: the import line only changes what Claude Code loads. Other tools follow their own rules. The `--keep-agents-md` choice is not remembered, so pass it on every apply.

## Dev containers

Keep your own container setup out of the team repo.

```text
.incognito/devcontainer/mine/devcontainer.json
```

```sh
git incognito adapters apply --tool devcontainer
```

The folder shows up as `.devcontainer/mine/`, hidden through the local exclude. Dev container tools list a folder under `.devcontainer/` that holds a `devcontainer.json` as an extra configuration, so you pick it next to the team's own.

Limits: it is experimental, and not every dev container tool is tested. A tracked `.devcontainer/mine/` stops apply, as for every adapter.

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
- Continue: rules go in `.continue/rules/` (singular `rule` is ignored). Each link is excluded on its own, so tracked rules in that folder stay untouched.
- Cline: rules go in the `.clinerules/` folder. If your team tracks a single `.clinerules` file, apply refuses.
- Roo Code: rules go in `.roo/rules/`. Mode folders such as `.roo/rules-code/` are not generated.
- Zed: it loads the first match of `.rules`, `.cursorrules`, `.windsurfrules`, `.clinerules`, then `AGENTS.md` and others. A private `.rules` hides a tracked `AGENTS.md` from Zed while it exists.
- Not added: Gemini CLI documents only `GEMINI.md` (global and project root, no private variant), and Aider has no auto-loaded file (you pass `--read`). Neither has a safe untracked location.
- Windows: the adapter code cross-compiles, and CI runs the suite on Windows in three shards, with tests that need symlinks skipped when the runner cannot create them. Linked adapters (devcontainer, Continue, Roo) are untested there with real links. Creating a link needs developer mode or the symlink privilege. If it fails, apply stops with exit code 2 and a message, and there is no copy fallback.
