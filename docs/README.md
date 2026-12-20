# git-incognito docs

## Get started

- [Install and first run](../README.md#install): one line, then `init`, `link` and `adopt`.
- [Command overview](commands.md): every command in one table.
- [Demo](demo.md): see a leak get blocked in a throwaway project, no setup.

## Guides

- [Team repo](guides/team-repo.md): keep your own skills and agent rules in a company repo.
- [Open source contributor](guides/oss-contributor.md): notes next to a project you patch.
- [Consultant with client repos](guides/consultant.md): one dedicated private store per client.
- [Keep CLAUDE.md out of git](guides/keep-claude-md-out-of-git.md): hide agent instruction files from the team repo.
- [Stop agents leaking notes](guides/stop-agents-leaking-notes.md): the guard, the airlock and a secret scan.
- [CI backstop](guides/ci-backstop.md): fail a PR that got past skipped hooks.
- [GitHub Action](github-action.md): install a verified release in CI and run the leak check.
- [Share agent rules with a team](guides/share-agent-rules-with-a-team.md): what works today and what is missing.
- [AI tools and MCP](adapters.md): adapters for Claude Code, Codex, Cursor and Copilot, plus the [MCP server](mcp.md).

## Concepts

- [Why a private layer](why-private-layer.md): the problem, why `.gitignore` fails and how the layers fit.

## Reference

- [Commands](commands.md)
- [JSON output](json-schema.md): the pinned `--json` fields.
- [Go and Node API](sdk.md): use git-incognito from code (experimental).
- [Integrations](integrations.md): pre-commit, lefthook, husky, CI, MCP, completion.
- [Environment variables](env.md): every variable in one table. Per feature: [guard](guard.md#environment-variables), [adapters](adapters.md#environment-variables), [MCP](mcp.md#environment-variables)
- [Leak guard](guard.md)
- [Airlock](airlock.md): block agent tool calls that copy private notes.
- [Secret scan for agent files](guard-scan.md)
- [Browser playground](playground.md)
- [Setup wizard](wizard.md): detect, hide, guard and scan in one step.
- [Canary markers](canary.md)
- [Audit log](audit.md)
- [Format versions and migrations](migrations.md): check and upgrade the files kept on disk.
- [Hook managers](hooks-managers.md): lefthook, husky and pre-commit snippets.
- [Encrypted spaces](spaces.md): share a folder of notes with teammates through the private remote, stored encrypted.
- [Testing](testing.md): CI jobs, fuzzing and the benchmark gate.
- [Reliability and crash safety](reliability.md)
- [Git compatibility](git-compat.md): supported versions and how git is run.
- [Agent file lint](lint.md)
- [Sync across machines](sync.md)
- [Hide and show the layer](toggle.md)
- [Repair a broken setup](doctor.md): `doctor --fix`.
- [Signed leak receipts](attest.md)
- [Guard benchmark](bench.md): measured recall and false positives.
- [Benchmarks on a larger repo](benchmarks.md): timings for the guard check, sync and the push hook.
- [Context packs](pack.md): the right notes for a task, within a token budget.
- [Policy and `up`](policy.md): one file, one command to set up a clone.
- [Worktrees and monorepos](worktrees.md)
- [Agent files hiding each other](adapters.md#when-agent-files-hide-each-other)
- [Adapters](adapters.md)
- [Write your own adapter](adapter-authoring.md): `adapters validate` and `adapters schema`.
- [How it compares](comparison.md): `.gitignore`, git-crypt, secret scanners, git-layer, ai-rizz, jj and plain exclude.
- [Tool compatibility](compatibility.md): what is tested, what is docs only, and known gotchas per tool.
- [Editors and Git clients](editors.md): how VS Code and others show the notes folder, and `editor vscode` to hide it.
- [AI agents: plugin and hooks](ai-agents.md)
- [MCP server](mcp.md)
- [Architecture](architecture.md)
- [Releasing](releasing.md)
- [Threat model](threat-model.md): what it protects, what it does not, and the attacker it assumes.
- [FAQ and safety rules](faq.md)
- [v0 spec](v0-spec.md)

For language models, see [llms.txt](https://glincker.github.io/git-incognito/llms.txt).
