# Lint agent files

`git incognito lint` checks your agent instruction and settings files for risky or conflicting content. It never writes. [`guard scan`](guard-scan.md) finds secrets. Lint finds the other problems.

```sh
git incognito lint
git incognito lint --severity warn
```

## What it reads

`CLAUDE.md`, `CLAUDE.local.md`, `AGENTS.md`, `AGENTS.override.md`, `.cursorrules`, `.windsurfrules`, `.mcp.json`, `.github/copilot-instructions.md`, `.claude/settings*.json`, `.claude/rules`, `.cursor/rules`, `.codex`, `.windsurf/rules`, and the notes folders `.incognito/rules` and `.incognito/prompts`. Symlinks are skipped.

## Flags
| Flag | Meaning |
| --- | --- |
| `--agent-files` | Lint the default list above. This is already the default. |
| `--paths a,b` | Lint these files or folders instead. Plain arguments work too. |
| `--format` | `text` (default), `json` or `sarif`. The global `--json` flag means `--format json`. |
| `--severity` | Lowest severity that fails the run: `warn` or `error` (default). |

Exit codes: `0` clean or below the gate, `2` findings at or above it, `1` error.

## Rules
| Id | Severity | Flags |
| --- | --- | --- |
| `perm-bare-bash` | error | A bare `Bash` or `Bash(*)` allow rule. |
| `perm-skip-prompts` | error | `bypassPermissions`, skipped danger prompts, or a bypass flag in a config file. |
| `perm-destructive-allow` | error | Allow rules for `rm -rf`, force push, `reset --hard`, pipe-to-shell or `sudo`. |
| `perm-wildcard-network` | warn | `curl:*`, `ssh:*`, bare `WebFetch` and similar. |
| `hook-remote-script` | error | A hook command that runs a script fetched from the network. |
| `mcp-broad-root` | error | An MCP server rooted at `/`, `~` or a whole home folder. |
| `mcp-unpinned-package` | warn | `npx` or `uvx` without a package version. |
| `personal-email`, `personal-home-path`, `personal-hostname`, `personal-phone` | warn | Personal data. Reports show `[redacted]`, never the value. |
| `injection-ignore-rules` | error | "Ignore previous instructions" and similar. |
| `injection-exfiltrate` | error | Send files, keys or history to a URL. |
| `injection-disable-logging` | error | Turn off audit logging or hide actions from the user. |
| `conflict-directive` | warn | Opposite rules in two files: tabs and spaces, semicolons, quote style. |
| `oversize-file` | warn | A file over the token limit, with an estimate. |
| `duplicate-rule` | warn | The same line in two files. |
| `shadowed-agents` | warn | `AGENTS.md` next to a `CLAUDE.md` that does not import it. |

Every finding has a file, line, column, explanation and fix.

## Limits you can change
| Variable | Default | Use |
| --- | --- | --- |
| `GITINCOGNITO_LINT_MAX_TOKENS` | 4000 | Token limit per file. Tokens are bytes divided by four. |
| `GITINCOGNITO_LINT_DUP_MIN_CHARS` | 40 | Shortest line that counts as a duplicate. |
| `GITINCOGNITO_LINT_MAX_FILE_BYTES` | 1048576 | Most bytes read from one file. |

## Run it in CI

```yaml
- run: git incognito lint --format sarif > lint.sarif
  continue-on-error: true
- uses: github/codeql-action/upload-sarif@v3
  with:
    sarif_file: lint.sarif
```

Remove `continue-on-error` to fail the job on errors. The log is SARIF 2.1.0. Fix text is in each rule's help and each result message.

## Limits

- The checks are heuristics, so expect misses and some false hits.
- Phrase rules match English only.
- Conflicts use a short list of paired directives and compare different files only.
- Nested `AGENTS.md` files are found only through `--paths`.
