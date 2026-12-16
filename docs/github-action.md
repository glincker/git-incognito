# GitHub Action

`glincker/git-incognito` is a composite action. It installs a release binary, runs one git-incognito command and fails the job if the command fails. No Go toolchain is needed. It runs on Linux and macOS runners.

## Use it as a leak check

```yaml
name: incognito-guard
on:
  pull_request:
  push:
permissions:
  contents: read
jobs:
  guard:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: glincker/git-incognito@v0.6.0
        with:
          version: v0.6.0
          command: ci
          args: check --range ${{ github.event.pull_request.base.sha || github.event.before }}..${{ github.event.pull_request.head.sha || github.sha }}
```

`git incognito ci init --write` creates this file for you. The rules `ci check` applies are in [ci-backstop.md](guides/ci-backstop.md).

## Inputs

| Input | Default | Meaning |
| --- | --- | --- |
| `version` | `latest` | Release to install: `latest` or a tag such as `v0.6.0`. Pin a tag in CI so a new release cannot change your check. |
| `command` | `version` | One git-incognito command, a single lowercase word such as `ci` or `guard`. |
| `args` | empty | Arguments for the command, split on spaces. |

The action ref (`@v0.6.0`) and the `version` input are separate. The ref pins the action scripts, `version` pins the binary. Use the same tag for both.

## What the action checks

- The archive for the runner's OS and CPU is downloaded from the GitHub release.
- Its sha256 is compared with the release `checksums.txt`. A mismatch stops the job before anything runs.
- The binary goes into a temporary directory and is added to `PATH` for the later steps of the job.
- The command's exit code becomes the step result. `ci check` exits 2 on a leak.

The sha256 check proves the archive matches the release's checksum list. To also verify the signature on that list, see [releasing.md](releasing.md).

## Job summary

With `command: ci` the action writes a summary to the job page. It lists the rule, commit and path of each finding and a count per rule. It never contains the finding detail, a matched value or note text. A clean run says so.

A run that leaks one notes path and one token looks like this:

```text
### git-incognito guard

**Blocked: 2 finding(s).**

| Rule | Commit | Path |
| --- | --- | --- |
| notes-path | b54728fa8d1a | .incognito/n.md |
| secret | b54728fa8d1a | cfg.txt |

Counts by rule:

- notes-path: 1
- secret: 1
```

The job log shows the same findings from the command itself, and the step exits 2.

The summary needs `jq`, which the GitHub-hosted runners include. On a runner without it the step still runs and fails correctly, only the summary is skipped.

## How this repo tests it

The `action` workflow builds a snapshot release, serves it on loopback and runs the action twice: once over a clean range, once over a local commit that adds a file under `.incognito/`. The second step must fail. The `ci` workflow also runs `command: version` against the same snapshot.

## Limits

- Windows runners are not supported.
- `args` is split on whitespace, so an argument with a space in it cannot be passed.
- The summary is written for `command: ci` only.
