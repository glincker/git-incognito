# Integrations

git-incognito is one binary with a stable `--json` output ([json-schema.md](json-schema.md)). Everything below calls that binary, so install it first (`brew`, `npm i -g git-incognito`, the install script or `go install`).

| Integration | Use it for | Section |
| --- | --- | --- |
| Git hooks | Block leaks in every clone, no extra tools | [Git hooks](#git-hooks) |
| pre-commit framework | Teams that already run `pre-commit` | [pre-commit](#pre-commit-framework) |
| lefthook | Teams that run lefthook | [lefthook](#lefthook) |
| husky | JS repos that run husky | [husky](#husky) |
| GitHub Action | CI check on a pull request | [GitHub Action](#github-action) |
| MCP server | Agents that read your notes | [mcp.md](mcp.md) |
| Go SDK | Your own Go tools (experimental) | [sdk.md](sdk.md) |
| Node wrapper | Your own Node tools (experimental) | [sdk.md](sdk.md#node) |

## Git hooks

```sh
git incognito guard install
```

Writes a `pre-commit` and a `pre-push` hook for this clone. See [guard.md](guard.md).

## pre-commit framework

The repo ships a `.pre-commit-hooks.yaml`. Add this to your `.pre-commit-config.yaml`:

```yaml
repos:
  - repo: https://github.com/glincker/git-incognito
    rev: v0.4.1
    hooks:
      - id: git-incognito-guard
      - id: git-incognito-scan
```

| Id | Runs | What it does |
| --- | --- | --- |
| `git-incognito-guard` | `git-incognito guard check --staged` | Blocks staged changes that copy private notes, blocked paths or block words. |
| `git-incognito-scan` | `git-incognito guard scan --staged` | Blocks secrets in staged agent config files. |

Both use `language: system`, so the binary must be on `PATH`. They do not take file names and always run, because the guard reads the staged diff itself. A leak exits 2 and fails the commit. Pin `rev` to the latest release tag.

## lefthook

```yaml
# lefthook.yml
pre-commit:
  commands:
    git-incognito-guard:
      run: git-incognito guard check --staged
    git-incognito-scan:
      run: git-incognito guard scan --staged
```

## husky

```sh
# .husky/pre-commit
git-incognito guard check --staged
git-incognito guard scan --staged
```

## GitHub Action

```yaml
- uses: glincker/git-incognito@vX.Y.Z
  with:
    command: guard
    args: check --range origin/main..HEAD
```

The action installs a verified release, then runs one command. See [releasing.md](releasing.md).

## Shell completion

```sh
# bash: add to ~/.bashrc
source <(git-incognito completion bash)

# zsh: add to ~/.zshrc, after compinit
autoload -U compinit && compinit
source <(git-incognito completion zsh)

# fish
git-incognito completion fish > ~/.config/fish/completions/git-incognito.fish

# PowerShell: add to your profile
git-incognito completion powershell | Out-String | Invoke-Expression
```

Completion covers the top level command names for `git-incognito`.
