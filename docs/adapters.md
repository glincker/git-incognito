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
| `cursor` | experimental | `.cursor/rules/<name>.mdc` with `alwaysApply: true` frontmatter |
| `copilot` | stable | `.github/copilot-instructions.md`, merged from rules |
| `windsurf` | experimental | `.windsurf/rules/<file>` (links) |
| `devcontainer` | experimental | `.devcontainer/<name>/` (links), one extra configuration per folder |
| `continue` | experimental | `.continue/rules/<file>` (links) |
| `cline` | experimental | `.clinerules/<file>` (links) |
| `roo` | experimental | `.roo/rules/<file>` (links) |
| `zed` | experimental | `.rules`, merged from rules |
| `junie` | experimental | `.junie/rules/<file>` (links) |
| `kilo` | experimental | `.kilocode/rules/<file>` (links) |
| `augment` | experimental | `.augment/rules/<file>` (links) |
| `amazonq` | experimental | `.amazonq/rules/<file>` (links) |
| `kiro` | experimental | `.kiro/steering/<file>` (links) |

What we tested and what stays unconfirmed per tool: [compatibility.md](compatibility.md).

## Commands

```sh
git incognito adapters list                       # ids, status, origin
git incognito adapters apply [--tool id] [--dry-run] [--keep-agents-md=false]
git incognito adapters status
git incognito adapters remove [--tool id]
```

Without `--tool`, only stable adapters are used. Experimental ones need `--tool`, for example `--tool windsurf`. Applied items are recorded in a manifest under `~/.incognito/state`, so `remove` only removes what apply created. User adapters live in `~/.incognito/adapters/*.toml` and replace a built-in with the same id. To write one, see [adapter-authoring.md](adapter-authoring.md).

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

```sh
git incognito adapters scaffold devcontainer mine
git incognito adapters apply --tool devcontainer
```

`scaffold` writes a starter `.incognito/devcontainer/mine/devcontainer.json` with a `name` and an `image`. It refuses to overwrite an existing file (exit code 2). Names allow letters, digits, dash, underscore and dot, and cannot start with a dot or dash. You can also write the file yourself.

`apply` then links `.devcontainer/mine/` to that folder, hidden through the local exclude. Your team's tracked `.devcontainer/devcontainer.json` is never touched.

`git incognito setup` lists a tracked `.devcontainer/` or `.devcontainer.json` as `tracked` and points at this adapter. It does not hide them. An untracked `.devcontainer/` is not offered.

### How tools find the folder

The dev container spec looks for `devcontainer.json` in three places, in this order:

1. `.devcontainer/devcontainer.json`
2. `.devcontainer.json`
3. `.devcontainer/<folder>/devcontainer.json`, one level deep

The spec allows several of these at once and says tools should let you pick. Your `mine` folder is the third kind, so it shows up next to the team's own.

### The symlink and the container

The link is a relative symlink: `.devcontainer/mine` points to `../.incognito/devcontainer/mine`. The container mounts the workspace folder, which the spec says should be the repo root. `.incognito/` sits inside the repo root, so the target is inside the mount and the link resolves in the container.

It breaks if the mount does not cover the repo root. Examples: a monorepo setup that mounts only a sub-folder, or a `workspaceMount` that points elsewhere. Then the target is outside the container and the config is empty there. Mount the repo root and set `workspaceFolder` to the sub-folder instead.

### Tested

The reference `devcontainer` CLI (version 0.93.0) was run on macOS with Docker. With `--config .devcontainer/mine/devcontainer.json` it found the config through the link and started the container. Inside, `/workspaces/app/.devcontainer/mine` resolved to the notes folder and `devcontainer.json` read back correctly.

### Not verified

- The VS Code Dev Containers extension, Codespaces and JetBrains were not run. The spec does not say whether tools follow a symlinked `<folder>`, so they may differ. If your tool skips it, copy the folder in place of the link.
- The picker that offers the extra configuration was not exercised. The test passed the config path directly.
- Relative symlinks inside a bind mount work on Linux and macOS hosts. Windows hosts with Docker Desktop are untested.
- Tools that clone the repo into a volume (cloud and "clone in volume" modes) never see `.incognito/`, so the extra configuration is missing there.

Limits: it is experimental. A tracked `.devcontainer/mine/` stops apply, as for every adapter.

## Environment variables

Adapters read none. The home directory follows `GITINCOGNITOR_HOME` like every other command.

## Safety notes

- Apply refuses a target that is tracked, already exists unmanaged, or sits below a symlinked parent.
- Merged files carry a header telling you to edit the notes, not the generated file.
- `--dry-run` prints the plan and writes nothing. Use `--json` for machine output.

## Limits

- Codex: `AGENTS.override.md` takes precedence over `AGENTS.md` in the same directory, so while it exists Codex skips a shared `AGENTS.md` at the project root. The file is capped at 32 KiB (32768 bytes), and apply fails with exit code 2 if the merged rules are larger.
- Cursor: a forum report (confirmed by Cursor staff as a likely regression) says Cursor 2.1.50 on macOS did not give agents rules that are listed in `.git/info/exclude`. We have not reproduced it. Run the one-minute check in [compatibility](compatibility.md#cursor-and-gitinfoexclude-unconfirmed) after you apply the adapter.
- Copilot: if your team tracks `.github/copilot-instructions.md`, apply refuses and leaves it alone.
- Windsurf: current docs name `.devin/rules` as primary and `.windsurf/rules` as imported legacy, hence experimental.
- Continue: rules go in `.continue/rules/` (singular `rule` is ignored). Each link is excluded on its own, so tracked rules in that folder stay untouched.
- Cline: rules go in the `.clinerules/` folder. If your team tracks a single `.clinerules` file, apply refuses.
- Roo Code: rules go in `.roo/rules/`. Mode folders such as `.roo/rules-code/` are not generated.
- Zed: it loads the first match of `.rules`, `.cursorrules`, `.windsurfrules`, `.clinerules`, then `AGENTS.md` and others. A private `.rules` hides a tracked `AGENTS.md` from Zed while it exists.
- JetBrains Junie: rules go in `.junie/rules/`. Junie reads them together with a root `AGENTS.md`. The adapter never writes `.junie/AGENTS.md`, which Junie checks first.
- Kilo Code: docs call `.kilocode/rules/` legacy but still include it automatically. The newer `.kilo/rules/` needs an entry in `kilo.jsonc`, a tracked file, so it is not used.
- Augment: rules go in `.augment/rules/` at the workspace root. User rules in `~/.augment/rules/` are out of scope.
- Amazon Q Developer: rules go in `.amazonq/rules/`.
- Kiro: steering files go in `.kiro/steering/`. Only files with inclusion `always` (the default) load in the CLI. Set other modes in the note's frontmatter.
- Skipped: OpenCode, Goose, Amp and Warp document only `AGENTS.md` (and `.goosehints`, `WARP.md`), which teams track, and no personal project variant.
- Skipped: Trae, because the docs page could not be read in full to confirm the `.trae/rules` loading rules.
- Not added: Gemini CLI documents only `GEMINI.md` (no `.gemini` folder or private variant for a project), and Aider loads files only through `--read` or the `read` key in `.aider.conf.yml`, which is a config file. Neither has a safe untracked location.
- Windows: the adapter code cross-compiles, and CI runs the suite on Windows in three shards, with tests that need symlinks skipped when the runner cannot create them. Linked adapters (devcontainer, Continue, Roo) are untested there with real links. Creating a link needs developer mode or the symlink privilege. If it fails, apply stops with exit code 2 and a message, and there is no copy fallback.
