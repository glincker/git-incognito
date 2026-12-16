# Stop agents leaking notes

An agent can copy your private notes into a commit message, a PR body or a web call. Three checks catch that: the guard, the airlock and a secret scan.

## 1. Block leaks at commit and push

```sh
git incognito link --guard
git incognito guard words add codename-falcon
git incognito guard check --staged
```

The hooks compare added lines with a fingerprint index of your notes. A match blocks the commit and names the note.

## 2. Block leaks in agent tool calls

The airlock checks text before Claude Code runs a commit, a `gh` call, `curl` or an MCP tool that writes.

```sh
git incognito guard install --airlock --print   # preview, writes nothing
git incognito guard install --airlock           # adds it to .claude/settings.local.json
```

It prints the matching note path and exits 2, which blocks the call. Only Claude Code is covered. Details: [airlock](../airlock.md).

Test any text with `git incognito guard check --stdin --kind pr-body`.

## 3. Scan agent files for secrets

```sh
git incognito guard scan              # agent files on disk
git incognito guard scan --history    # also every past revision
```

It finds tokens in `.claude/`, `.cursor/`, `CLAUDE.md`, `.mcp.json` and similar files. It prints a short preview, never the full value. If it finds one, rotate the credential first. Details: [guard-scan](../guard-scan.md).

## 4. Plant a canary

```sh
git incognito canary plant
git incognito canary check --range origin/main..HEAD
git incognito canary watch --url https://example.com/page --once
```

A canary is a marker line in a note. If it shows up in a diff or a public page, the note was copied. Details: [canary](../canary.md).

## Limits

- These are heuristics. Paraphrased or translated notes are not caught.
- `git commit --no-verify` skips the hooks.
- A clean secret scan is not proof of no secrets.
