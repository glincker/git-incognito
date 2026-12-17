# CI backstop for skipped hooks

The local guard runs as git hooks. `git commit --no-verify` and `git push --no-verify` skip them, and a teammate may not have them installed. A CI check on the server catches what got through, before it is merged.

## Quick start

In the repo you want to protect:

```sh
git incognito ci init --write
```

This creates `.github/workflows/incognito-guard.yml` and refuses to overwrite an existing file. Without `--write` it prints the workflow instead. The workflow runs on `pull_request` and `push`, installs the verified release with the `glincker/git-incognito` action, and runs `git incognito ci check --range <base>..<head>` over the commits of the PR or push. `--tag v0.6.0` picks the pinned release. A development build pins `v0` and installs the latest release.

Commit the file. A leak now fails the check with exit code 2:

```text
$ git incognito ci check --range HEAD~1..HEAD
guard: [secret] 75676f927d05 cfg.txt: added line looks like a secret (github-token)
guard: blocked, 1 finding(s). Move the content into .incognito/ or remove it.
```

Make the check required in the branch protection rules, or a failing run only warns.

## What the runner can check

A CI runner has no `~/.incognito` store, no private notes and no fingerprint index. So `ci check` does not run the content fingerprints that `guard check` uses locally. It runs the rules that need none of that, on every commit in the range (added lines and commit messages):

| Rule | Source | Finding kind |
| --- | --- | --- |
| Any path under `.incognito/`, and `CLAUDE.local.md` | built in | `notes-path`, `managed-path` |
| Path globs | `guard.block` and `private.globs` in `.github/incognito-ci.toml` | `blocked-path` |
| Block words, case-insensitive | `guard.words` in the same file, and the `GITINCOGNITO_CI_WORDS` variable | `block-word` |
| Secret formats (GitHub, AWS, Slack, Stripe, JWT, private keys, URL passwords and others) and high entropy strings next to a credential word | built in, same detectors as `guard scan` | `secret` |
| A canary marker line (`<!-- build: <24 hex> -->`) | built in | `canary-marker` |

The policy file uses the [policy](../policy.md) format. Example:

```toml
schema = 1
[guard]
block = ["scratch/**"]
words = ["codename-falcon"]
```

The file is committed, so anyone who can read the repo can read the words in it. For words that are themselves private, put them in a repository secret named `GITINCOGNITO_CI_WORDS` (comma separated). The generated workflow already passes it through. A finding names the rule and the path, never the secret value or a note.

## Other CI providers

Print a starter file and merge it into your pipeline:

```console
$ git incognito ci init --provider gitlab      # or bitbucket, azure
```

Each one installs the pinned release with `install.sh`, which checks the download against the release checksums, then runs `ci check` on the PR range.

## Show findings in GitHub code scanning

`--sarif <file>` writes a SARIF 2.1.0 log next to the normal output. The file is written even when the check blocks. Results carry the path, the line range and a stable id, never file text.

```yaml
- run: git-incognito ci check --range "$BASE..$HEAD" --sarif incognito.sarif
- if: always()
  uses: github/codeql-action/upload-sarif@v3
  with:
    sarif_file: incognito.sarif
```

The job needs `security-events: write`. `guard check --sarif` works the same way on a developer machine.

## What it cannot catch

- **Pasted note text.** Without the index, a copy of a note that has no secret, word or marker in it passes. This is the main gap against the local guard.
- **Words you did not list.** The runner knows only the words in the policy file and the secret.
- **Canary ownership.** It cannot tell whose canary it saw, only that one is present. Use the local `canary` command to name the note.
- **Paraphrase and translation**, as with the local guard.
- **History it is not given.** It scans the range of the PR or push. Older commits are not rescanned.
- **A force-pushed branch** that skips the CI run, or a repo where the workflow was removed.
- **A provider with no template.** `ci init --provider` prints GitHub, GitLab, Bitbucket and Azure files. Anything else can run `git incognito ci check --range base..head`, as long as the binary is installed and the history is fetched in full.

Treat it as a net under the hooks, not as a replacement. To catch note text in a commit before it is pushed, keep the local hooks installed with `git incognito link --guard`.

## Teams on a hook manager

Install the same local guard through your manager: see [hook managers](../hooks-managers.md).
