---
name: git-incognito
description: Work in a project that keeps private notes in .incognito/ with git-incognito. Use when the project has an .incognito folder, when asked to read or update private notes, or before committing or pushing.
---

# Private notes with git-incognito

This project keeps private notes in `.incognito/`. They live in a separate private repo and must not reach the team repo.

## Rules

- Do not read or edit `.incognito/` with file or shell tools. A hook blocks it.
- Read notes through the MCP tools: `notes_search`, `notes_read`, `notes_list`, `context_pack`.
- Never copy note contents into code, comments, commit messages or pull request text.
- Before a commit or push, run `git-incognito guard check --staged` and fix every finding.

## Useful commands

```sh
git-incognito status                  # is this project linked, is it in sync
git-incognito guard check --staged    # scan staged changes for leaks
git-incognito pack "<task>"           # a context pack from the notes
git-incognito sync                    # push notes to the private remote
```

If a command is not found, the git-incognito binary is not on PATH. Tell the user instead of working around it.
