# Setup wizard

`git incognito setup` (or `git incognito init --wizard`) gets a repo private in one step. It finds the agent and notes files that coding tools leave behind, shows a plan, hides them, installs the guard hooks and runs a first secret scan.

It checks 27 tools: Claude Code, Codex, Cursor, Aider, Windsurf, Cline, Roo Code, GitHub Copilot, Continue, Gemini CLI, Zed, Amp, Goose, Junie, Kiro, Trae, Augment, opencode, Qodo, Tabnine, Cody, Replit Agent, Bolt, Warp, Crush, Qwen Code and Gemini Code Assist. Paths include `CLAUDE.md`, `AGENTS.md`, `.cursor/`, `.aider*`, `.windsurfrules`, `.clinerules`, `.github/copilot-instructions.md`, `.continue/` and `GEMINI.md`.

## Usage

```
git incognito setup [--yes] [--dry-run] [--json]
git incognito init --wizard [--yes] [--dry-run] [--json]
```

- No flag: prints the plan and asks `[y/N]`. Nothing is written without a yes.
- `--yes`: apply without asking.
- `--dry-run`: print the plan only.
- `--json`: structured output. With `--json` and no `--yes` it only plans.

## What it does

1. Detects known paths in the repo root. Symlinks are never followed. File contents are not read for detection.
2. Classifies each path:
   - `untracked`: hidden by adding an anchored line to `.git/info/exclude`.
     To move rule, prompt and skill files into the notes instead, run `git incognito adopt --tools` (plan) and `--apply`.
     This includes the per-machine files `.claude/settings.local.json` and `CLAUDE.local.md`, which Claude Code documents as local to one machine. `link` hides `.claude/settings.local.json` the same way.
   - `tracked`: left alone. A tracked `AGENTS.md` is shared with your team, so it is only reported.
   - `hidden`: already ignored, nothing to do.
3. Installs the pre-commit and pre-push guards (same as `guard install`).
4. Runs the agent file secret scan (same as `guard scan --agent-files`). Exit code is 2 if it finds anything.

It does not create a store or a remote, and it does not touch your home settings. Run `git incognito hooks install` for the Claude Stop hook and `git incognito up` for the private layer.

## Real output

```
$ git incognito setup --yes
checked 27 tools, found 6 paths
  untracked Aider            .aider.conf.yml: hide in the local git exclude
  untracked Continue         .continue: hide in the local git exclude
  untracked Cursor           .cursor: hide in the local git exclude
  tracked   Codex            AGENTS.md: keep (tracked and shared, review it yourself)
  untracked Claude Code      CLAUDE.md: hide in the local git exclude
  untracked Gemini CLI       GEMINI.md: hide in the local git exclude
then: install the pre-commit and pre-push guards, run a secret scan
hidden 5 paths, hooks ok, scan: 3 files, 0 findings
```

A second run is a no-op: the same paths show as `hidden` and `hidden` in the JSON result is empty.

## Limits

- Only the repo root and the listed `.github/` paths are checked, not nested packages.
- Hiding uses the local exclude, so a file that is already tracked stays tracked. Use `git rm --cached` yourself if it is private.
