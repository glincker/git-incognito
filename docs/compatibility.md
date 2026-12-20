# Tool compatibility

Each adapter writes files a tool is documented to read. This page says which parts we checked, which we did not, and which gotchas come with a source.

Status column:

- **tested**: the repo's own Go tests run our output shape (paths, links, headers, refusals). No real AI tool was started.
- **docs only**: we read the vendor page. We did not watch the tool load the file.
- **unconfirmed**: no page or test settles it.

Dates: pages read on 2026-12-20.

## Matrix

| Adapter | Path we write | Kind | Output shape | Tool behavior | Official page read |
| --- | --- | --- | --- | --- | --- |
| `claude` | `.claude/skills/<name>`, `.claude/commands/<file>`, `.claude/rules/<file>`, block in `CLAUDE.local.md` | links, plus a managed block | tested | docs only | [memory](https://code.claude.com/docs/en/memory) |
| `codex` | `AGENTS.override.md` | generated, 32 KiB cap | tested | unconfirmed | none readable (see below) |
| `cursor` | `.cursor/rules/<name>.mdc` | generated | tested | unconfirmed | none readable (see below) |
| `copilot` | `.github/copilot-instructions.md` | generated | tested | unconfirmed | not fetched |
| `windsurf` | `.windsurf/rules/<file>` | links | tested | docs only | [memories](https://docs.devin.ai/desktop/cascade/memories) |
| `devcontainer` | `.devcontainer/<name>/` | link | tested | tested for the reference CLI only | spec not re-read |
| `continue` | `.continue/rules/<file>` | links | tested | unconfirmed | not fetched |
| `cline` | `.clinerules/<file>` | links | tested | unconfirmed | not fetched |
| `roo` | `.roo/rules/<file>` | links | tested | unconfirmed | not fetched |
| `zed` | `.rules` | generated | tested | docs only | [rules.md in the Zed repo](https://raw.githubusercontent.com/zed-industries/zed/main/docs/src/ai/rules.md) |

"Output shape tested" means the checks in `internal/cli/adapters_test.go` (apply, idempotence, refusals, dry run, remove, drift, symlink escape, experimental layouts, dev container link). The dev container row is also covered by a manual run, described in [adapters.md](adapters.md#tested).

## Gotchas

| # | Tool | Gotcha | Status | Source |
| --- | --- | --- | --- | --- |
| a | Cursor | A forum report says Cursor 2.1.50 on macOS stopped giving agents rules listed in `.git/info/exclude`, while WSL on Windows still did. | unconfirmed for our output | [forum thread](https://forum.cursor.com/t/cursor-2-1-50-ignores-rules-in-git-info-exclude-on-mac-not-on-windows-wsl/145695) |
| b | Claude Code | `AGENTS.md` loads only when no Claude memory file exists. A private `CLAUDE.local.md` can hide it. | docs only | [adapters.md](adapters.md#when-agent-files-hide-each-other), [memory](https://code.claude.com/docs/en/memory) |
| c | Codex | `AGENTS.override.md` hides a tracked `AGENTS.md` in the same folder. `doctor` warns (`override-shadows`). | tested (the warning), docs only (Codex behavior) | [adapters.md](adapters.md#limits) |
| d | Zed | The first match wins: `.rules`, `.cursorrules`, `.windsurfrules`, `.clinerules`, `.github/copilot-instructions.md`, `AGENT.md`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`. Our `.rules` hides all the others. | docs only | [Zed rules.md](https://raw.githubusercontent.com/zed-industries/zed/main/docs/src/ai/rules.md) |
| e | Windsurf | Docs now name `.devin/rules/*.md` as primary. `.windsurf/rules/*.md` is imported by default as legacy, and both folders load. | docs only | [memories](https://docs.devin.ai/desktop/cascade/memories) |
| f | Windows | Linked adapters need symlink rights. If linking fails, apply exits with code 2 and there is no copy fallback. | tested (failure is typed, tests skip without symlinks), real links untested | [adapters.md](adapters.md#limits) |
| g | Claude Code | Symlinks in `.claude/rules/` are supported. A link whose target is outside the working directory counts as an external import and needs approval first. Our target is `.incognito/`, inside the repo. | docs only | [memory](https://code.claude.com/docs/en/memory) |
| h | Windsurf | `AGENTS.local.md` is documented as the place for personal rules kept out of version control. We do not use it yet. | docs only | [memories](https://docs.devin.ai/desktop/cascade/memories) |

### Cursor and `.git/info/exclude` (unconfirmed)

What the thread says:

- Cursor 2.1.50 on macOS did not provide `.cursor/rules` entries listed in `.git/info/exclude` to agents. WSL on Windows 11 did.
- Staff called it a likely regression, said their docs mention only `.gitignore`, and logged support for `.git/info/exclude` as a feature request. No fix or date was given.
- The reporter tried a `.cursorignore` negation. It indexed the files, but they were still not given to agents.

What we could not settle:

- Our `.cursor/rules/<name>.mdc` files are excluded through `.git/info/exclude`, so the report may apply to them. We did not reproduce it.
- We could not read Cursor's rules docs. `https://cursor.com/docs/rules` and `https://cursor.com/docs` answered with a permanent redirect to a host that is not Cursor's. We did not follow it. So we have no vendor text on rule discovery, `.mdc` frontmatter or a per-user rules location.
- Copy mode would not help on its own. Our Cursor output is already a generated file, not a link, so the file type is not the cause. Only the exclude entry could matter.

One-minute check on your machine:

1. Run `git incognito adapters apply --tool cursor` with a rule such as `.incognito/rules/check.md` that says "The secret word is pelican".
2. Open the repo in Cursor and start a new agent chat.
3. Ask: "Quote the rule that mentions a secret word."
4. If it answers "pelican", the rule loads. If not, the rule is hidden from agents.

If it fails:

- Cursor's User Rules (global settings) are the only per-user location the thread mentions. The reporter says they lack activation criteria. We did not read a docs page that names another one.
- You can add the generated file to the repo's `.gitignore` instead, but that edits a tracked file and defeats the point. We do not do it.
- Report the result in the Cursor thread so staff can see it is not only macOS.

### Codex (unconfirmed)

The Codex page named in `codex.toml` redirected to a host we did not recognize, so we did not follow it. The 32 KiB cap and override precedence in [adapters.md](adapters.md#limits) come from earlier research and are not re-verified here. The cap is enforced by our own test (`TestAdaptersCodexSizeCap`).

### Zed version note

The Zed page says that from v1.4.0, Skills replaced on-demand Rules and the Rules Library. Always-on project files such as `.rules` still load, first match wins. The adapter doc URL in `zed.toml` returned 404 when we tried the web path, so the repo source was used.

## Windows symlinks

| Question | Answer | Status |
| --- | --- | --- |
| Do linked adapters work on Windows? | Not claimed. Linked adapters (`claude`, `windsurf`, `devcontainer`, `continue`, `cline`, `roo`) need symlinks. | unconfirmed |
| What happens without symlink rights? | Apply stops with exit code 2 and a message. | tested |
| Which adapters avoid links? | `codex`, `cursor`, `copilot`, `zed` write generated files. | tested (shape) |
| Does the suite run on Windows? | Yes, in CI, in three shards. Tests that need symlinks are skipped when the runner cannot create them. | docs only |

## Not checked

- No adapter was run in the real tool, except the dev container case in [adapters.md](adapters.md#tested).
- Continue, Cline, Roo, Copilot and Codex pages were not read for this page. Their rows say so.
- Tool versions move fast. Treat every "docs only" row as true on the date above.
