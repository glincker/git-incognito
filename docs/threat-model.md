# Threat model

What git-incognito protects, what it does not, and who it assumes you are defending against. Read this before you rely on it for anything sensitive.

## What it protects

You keep private files (agent rules, prompts, plans, research) in a project folder that also holds a shared repo. The goal is that those files do not reach the shared repo or its remote by accident.

- **Accidental commits.** Notes live in `.incognito/`, hidden through `.git/info/exclude`. A `git add .` does not stage them. The tool never writes a tracked file.
- **Copy and paste into tracked files.** The [guard](guard.md) blocks private paths, your block words and copies of your notes at commit and push. Matching uses normalised text, so case changes, rewrapping, comment prefixes and short excerpts of about 20 words or more are still found.
- **Agent tool calls.** The [airlock](airlock.md) blocks a commit message, PR body or web call that copies a note. The [agent hook](ai-agents.md) blocks a read of `.incognito/` in Claude Code, Codex, Cursor and Gemini CLI. The airlock covers Claude Code only.
- **Credentials in agent config.** [`guard scan`](guard-scan.md) looks for tokens in agent files and their history.
- **Loss of the laptop.** `sync` pushes notes to your own remote and `restore` rebuilds them.
- **Skipped hooks, on the server.** [`ci check`](guides/ci-backstop.md) and the [GitHub Action](github-action.md) re-run path, word, secret and canary checks in CI. They never see your notes, so they cannot do fingerprint matching.
- **A reader of your private remote.** Only inside an [encrypted space](spaces.md). Files there are age-encrypted for a fixed list of public keys.

## Attacker model

In scope:

- You, making a mistake: a wrong `git add`, a pasted paragraph, an agent that quotes a note.
- An AI coding agent that is not hostile but careless: it reads files it should not, or copies them into a commit or a PR.
- A teammate or reviewer who sees only the shared repo. They should learn nothing about your notes from it.
- For spaces: someone with read access to your private remote (host admin, leaked token, backup) and teammates who are not recipients.

Out of scope:

- Someone with access to your account or an unlocked machine. Notes are plain files on disk.
- A malicious agent or script that wants to get around the checks. It can run `git commit --no-verify`, encode text, or call the network itself.
- An attacker who can write to your private remote or to the guard's state directory.
- A compromised git, OS or shell.

## What it does not do

- **No encryption by default.** The private remote holds your notes in plain text. Pick a remote only you can reach. Spaces are the only encrypted path.
- **The guard is a heuristic, not access control.** `--no-verify` skips local hooks. Paraphrased or translated notes and encoded text (base64, URL escapes) are not caught. Look-alike letters from other scripts count as different words. Very short notes, under 48 bytes per chunk by default, are not fingerprinted. Accuracy numbers come from a synthetic corpus, see [bench](bench.md).
- **Airlock gaps.** Shell parsing is loose. A body built by another program, read from a pipe or written after the check can slip through. Codex and Cursor pre-tool hooks were not verified, so nothing is installed for them.
- **Agent hook gaps.** The shell check is a text match. A command that builds the path from variables gets through. A malformed event is allowed on purpose.
- **Secret scan is not complete.** It reports known formats and obvious assignments. It is not a replacement for a secrets manager.
- **Receipts prove a process ran.** A [signed receipt](attest.md) says the guard ran over a range. Anyone holding an allowed key can sign one without running it, and a leak the guard cannot see is not covered.
- **Canaries only work verbatim.** A [marker](canary.md) shows exposure only if it is copied as is. It tells you after the fact.
- **The audit log is tamper-evident, not tamper-proof.** The chain is plain SHA-256, not keyed. Someone who can rewrite the whole file can rebuild it. Keep an anchor hash somewhere else (`audit verify --anchor`). It records tool calls a hook reports, not shell reads like `cat`.
- **Spaces are an MVP.** No forward secrecy, partial revocation, no per-note access control, the manifest is not signed, and the clear folder on your disk is unprotected. Full list: [spaces](spaces.md#what-it-does-not-do).
- **Merging is by paragraph.** Sync is not real time and two edits in one paragraph conflict. Binary files are kept side by side, not merged.
- **Metadata leaks.** File names inside the private repo, note counts and sizes are visible to whoever reads that remote, including for spaces. The fingerprint index stays on your machine and holds hashes only.
- **Windows is beta.** Symlink handling is the least tested part.

## The private-remote check

Before `init`, `link` and `up` accept a notes remote, git-incognito tries to prove it is public. It blocks only on proof.

- GitHub: asked through `gh`, when `gh` is installed.
- gitlab.com, codeberg.org, bitbucket.org: one request with no credentials. Only a 200 answer counts as public.
- Self-hosted GitLab, Gitea, Forgejo: add the host with `GITINCOGNITO_REMOTE_HOSTS=git.example.org=gitlab,forge.example.org=gitea`. Kinds are `gitlab`, `gitea` and `bitbucket`. See [env.md](env.md).
- Any other host, and any local path: not checked.

A timeout, an unreachable host or a malformed host list never blocks. Set `GITINCOGNITO_SKIP_PRIVATE_CHECK=1` to skip the check.

## Limits worth repeating

1. A leak that gets past the guard is still a leak. Rotate anything sensitive that reached a public remote.
2. Keep secrets out of notes, even in a private remote.
3. Use the CI check as a second layer, since local hooks can be skipped.

## Reporting a problem

See [SECURITY.md](../SECURITY.md) for how to report a vulnerability.
