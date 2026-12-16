# Why a private layer

A shared repo has no place for your own agent files. This page explains the problem, why the usual fixes fail and how git-incognito fits together.

## The problem

You work in a company repo. You keep `CLAUDE.md`, `AGENTS.md`, prompts, plans and research next to the code, because that is where your tools read them.

Your team did not ask for them. Some are private on purpose. All of them sit in a folder that is one `git add .` from a public push.

## Why the usual fixes fail

| Fix | What goes wrong |
| --- | --- |
| Add the files to `.gitignore` | `.gitignore` is tracked, so the edit shows up in review. |
| Leave them untracked | One `git add .` publishes them. A new laptop loses them. |
| A private fork or branch | You must keep it in sync, and your notes still ride along with every rebase. |
| A global ignore file | It hides the files but does not back them up or stop a forced add. |

Agent tools add a second risk. They can save credentials into local settings files, and those files get committed like any other.

## How the layers fit

- **Shared layer.** The team repo, its history and its remote. git-incognito never writes a tracked file here.
- **Private layer.** `.incognito/` is a git worktree of a private store. It has its own history and a remote only you can reach. `.git/info/exclude` hides it, and that file is local.
- **Guard.** Git hooks check commits and pushes for private paths, block words and copies of your notes.
- **Airlock.** A Claude Code hook checks what an agent is about to send out, such as a commit message or a PR body.
- **Adapters and MCP.** They expose your notes to your AI tools as untracked, excluded files, or over a read-only server.

See [architecture](architecture.md) for the invariants and the [two-layer diagram](../README.md).

## What happens when you slip

You paste a private plan into a tracked file and commit. The pre-commit guard compares your added lines with a fingerprint index of your notes. It blocks the commit and names the note, never its text.

## What it does not do

- Outside an [encrypted space](spaces.md), it does not encrypt anything. The private remote holds your notes in plain text, so pick a remote only you can reach.
- It is not a secrets manager. Keep keys out of notes. `guard scan` helps find credentials in agent files.
- It is a safety net, not access control. `git commit --no-verify` skips local hooks.
- The guard is a heuristic. Paraphrased or translated notes are not caught. See the [benchmark](bench.md) for what it measures.
- Two machines can push the same notes, but merging edits from both is not built yet.
- Windows is untested.

Next: [keep CLAUDE.md out of git](guides/keep-claude-md-out-of-git.md), [stop agents leaking notes](guides/stop-agents-leaking-notes.md).
