# How git-incognito compares

git-incognito gives your private files their own history, a remote you control and a leak check. Other tools do part of that. Pick by the job.

Facts below come from each project's own README on 2026-12-20. Check them before you decide. Open an issue if one is out of date.

## At a glance

| | Own history and remote | Hides files from the shared repo | Blocks a leak at push | Agent tool adapters |
| --- | --- | --- | --- | --- |
| `.git/info/exclude` by hand | no | yes | no | no |
| [git-layer](https://docs.rs/crate/git-layer/0.1.5/source/README.md) | no | yes | not stated | not stated |
| [ai-rizz](https://github.com/Texarkanine/ai-rizz) | pulls rules from a source repo | local mode is git-ignored | not stated | Cursor rules and commands are named, others not stated |
| [git-crypt](https://www.agwa.name/projects/git-crypt) | no, same repo | no, encrypted copies are committed | no | no |
| [jj](https://docs.jj-vcs.dev/latest/config/) private commits | no, same repo | no, but jj refuses to push them | for those commits | no |
| git-incognito | yes | yes | yes, pre-push guard | yes, see [adapters](adapters.md) |

"Not stated" means the README does not say. It does not mean the tool cannot do it.

## git-layer

What it says: it manages `.git/info/exclude` so personal AI files stay out of git without touching `.gitignore`. It can scan for known AI files, add or remove entries, turn hiding off and on, and run a doctor check.

Choose it if you only want files hidden and nothing else. Choose git-incognito if you also want those files versioned, synced to another machine and checked before a push.

## ai-rizz

What it says: a shell script that pulls AI rules from a source repository. Rules can be local only (git-ignored), committed for the team, or global across repos. Rules can be grouped into rulesets.

Choose it if your main need is sharing and reusing rule sets from a rules repo. Choose git-incognito if your files are your own notes and plans and must never leave your control. The two can sit side by side.

## git-crypt

It encrypts chosen files inside the shared repo. Teammates can see that the files exist. Pick it when the team must share the content and you want it unreadable in the clone.

## jj

jj is a Git compatible version control system. Its `git.private-commits` setting is a revset of commits it refuses to push, and descendants of those commits are blocked too. Pick it if you want to move to a new workflow. git-incognito keeps plain git.

## Where git-incognito does not help

- It does not encrypt files for sharing with a team. Encrypted spaces exist, but they are an MVP. See [spaces](spaces.md).
- The guard is a heuristic. Paraphrased notes get through. See the [threat model](threat-model.md).
- Windows is beta.
