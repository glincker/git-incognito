# How git-incognito compares

git-incognito gives your private files their own history, a remote you control and a leak check. Other tools solve parts of this problem. Pick by the job.

Facts below come from each project's official docs on 2026-12-20. Check them before you decide. Open an issue if one is out of date. For git-incognito's own design and limits, see [why a private layer](why-private-layer.md) and the [threat model](threat-model.md).

## At a glance

| Tool | Own history and remote | Hides files from the shared repo | Blocks copied notes at commit or push | Finds credentials | Agent tool adapters |
| --- | --- | --- | --- | --- | --- |
| [`.gitignore`](https://git-scm.com/docs/gitignore) | no | yes, edits a tracked file | no | no | no |
| [`.git/info/exclude`](https://git-scm.com/docs/gitignore) by hand | no | yes, local only | no | no | no |
| [git-crypt](https://www.agwa.name/projects/git-crypt) | no, same repo | no, encrypted copies are committed | no | no | no |
| Secret scanners ([gitleaks](https://github.com/gitleaks/gitleaks), [TruffleHog](https://github.com/trufflesecurity/trufflehog)) | no | no | no | yes | no |
| [git-layer](https://docs.rs/crate/git-layer/0.1.5/source/README.md) | no | yes | not stated | not stated | not stated |
| [ai-rizz](https://github.com/Texarkanine/ai-rizz) | pulls rules from a source repo | local mode is git-ignored | not stated | not stated | Cursor rules and commands are named, others not stated |
| [jj](https://docs.jj-vcs.dev/latest/config/) private commits | no, same repo | no, but jj refuses to push them | for those commits | no | no |
| git-incognito | yes | yes, local only | yes, pre-commit and pre-push guard | agent config files only ([`guard scan`](guard-scan.md)) | yes, see [adapters](adapters.md) |

"Not stated" means the README does not say. It does not mean the tool cannot do it.

## .gitignore and .git/info/exclude

[`.gitignore`](https://git-scm.com/docs/gitignore) and `.git/info/exclude` use the same pattern syntax. Both tell git to ignore untracked files. `.gitignore` is committed with the repo. `.git/info/exclude` stays local inside `.git/`.

- **Protects:** untracked files from a normal `git add .` and `git status` noise.
- **Does not protect:** files already tracked by git (`git rm --cached` is needed first), a forced add ([`git add -f`](https://git-scm.com/docs/git-add)), text copied into a tracked file, or a lost laptop. Editing `.gitignore` also shows up in code review.

A global file set through [`core.excludesFile`](https://git-scm.com/docs/gitignore) works the same way across repos, with the same limits.

## git-crypt

[git-crypt](https://www.agwa.name/projects/git-crypt) encrypts chosen files inside the shared git repo using `.gitattributes`. People with the key see plain text on checkout. Everyone else sees encrypted blobs.

- **Protects:** the contents of committed files from readers who do not hold the key.
- **Does not protect:** file names, directory paths, commit messages, symlink targets, gitlinks or other metadata. All of those stay visible in the shared repo. It does not hide personal files from teammates or block pasted notes.

Pick it when a team must share encrypted files inside the same repository.

## Secret scanners (gitleaks and TruffleHog)

[gitleaks](https://github.com/gitleaks/gitleaks) scans git repos, directories, files and stdin for secret patterns such as API keys, tokens and passwords, including staged changes at pre-commit. [TruffleHog](https://github.com/trufflesecurity/trufflehog) scans git history and other sources for credentials, and can verify detected keys against the provider's API when supported (`--results=verified`).

- **Protects:** code and git history from known credential formats and, with TruffleHog, live verified keys.
- **Does not protect:** private prose notes, `CLAUDE.md`, plans or prompts that contain no secret pattern. They do not hide files or back them up.

## git-incognito

git-incognito keeps private files in `.incognito/`, a git worktree hidden through `.git/info/exclude` with its own history and a remote you control.

- **Protects:** accidental commits of private files, copies of notes in tracked files ([guard](guard.md)), reads of `.incognito/` in Claude Code, Codex, Cursor and Gemini CLI ([agent hook](ai-agents.md)), outgoing note copies in Claude Code ([airlock](airlock.md)), tokens in agent config files ([`guard scan`](guard-scan.md)) and lost laptops (`sync` and `restore`). [`ci check`](guides/ci-backstop.md) re-runs path, word, secret and canary checks in CI when hooks are skipped.
- **Does not protect:** plain text on your private remote outside an [encrypted space](spaces.md) (MVP). It is not a secrets manager or access control (`git commit --no-verify` skips local hooks). It does not replace a general credential scanner. The guard is a heuristic: paraphrased, translated or encoded text and chunks under 48 bytes get through. CI never sees your notes, so it cannot do fingerprint matching. Windows is beta.

Full list of limits: [threat model](threat-model.md).

## git-layer

What it says: it manages `.git/info/exclude` so personal AI files stay out of git without touching `.gitignore`. It can scan for known AI files, add or remove entries, turn hiding off and on, and run a doctor check.

Choose it if you only want files hidden and nothing else. Choose git-incognito if you also want those files versioned, synced to another machine and checked before a push.

## ai-rizz

What it says: a shell script that pulls AI rules from a source repository. Rules can be local only (git-ignored), committed for the team, or global across repos. Rules can be grouped into rulesets.

Choose it if your main need is sharing and reusing rule sets from a rules repo. Choose git-incognito if your files are your own notes and plans and must never leave your control. The two can sit side by side.

## jj

jj is a Git compatible version control system. Its `git.private-commits` setting is a revset of commits it refuses to push, and descendants of those commits are blocked too. Pick it if you want to move to a new workflow. git-incognito keeps plain git.

## When to combine them

These tools solve different problems and work well together.

| Combination | Why |
| --- | --- |
| git-incognito + gitleaks or TruffleHog | `guard scan` checks agent config files only. A credential scanner covers the rest of your code and history. See [integrations](integrations.md#using-it-next-to-gitleaks-or-trufflehog). |
| git-incognito + `.gitignore` | Put shared repo noise (build output, team local env files) in `.gitignore`. Keep your own agent files and notes in git-incognito so you never touch tracked files. |
| git-incognito + git-crypt | Use git-crypt for team config files that belong in the shared repo encrypted. Use git-incognito for personal notes whose names and contents must stay out of the shared repo. |
| git-incognito + ai-rizz | Pull shared team rule sets with ai-rizz. Keep personal plans and notes in git-incognito. |
