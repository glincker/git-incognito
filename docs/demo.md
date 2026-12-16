# Demo

`git incognito demo` shows the whole idea in under a second. It needs no network and does not touch your real setup.

```sh
git incognito demo [--keep] [--json]
```

## What it does

1. Makes a throwaway project and a local bare remote in a temp folder.
2. Runs `init` and `link --guard` in it.
3. Plants a private note in `.incognito/plan.md` and indexes it.
4. Pastes the note into `CHANGELOG.md` and stages it.
5. Runs `guard check --staged` and shows it blocked.
6. Deletes the temp folder.

Real output:

```
$ git incognito demo
[ok  ] create project: a throwaway git repo with a local bare remote, no network
[ok  ] link: private layer in .incognito/, guard hooks installed
[ok  ] private note: planted .incognito/plan.md (5 lines, never committed to the project)
[ok  ] stage a leak: pasted the note into CHANGELOG.md and staged it
[ok  ] guard check: BLOCKED: [fingerprint] CHANGELOG.md: 24 of 24 chunks match private notes (exit 2)
cleaned up the temp folder; your own config was not touched
```

## Safety

- `HOME`, `GITINCOGNITO_HOME` and the git identity point into the temp folder while the demo runs. Global and system git config are ignored. The variables are restored when it ends.
- The note text is invented. It is never printed, only paths and counts.
- The temp folder is created with mode 0700 and removed on exit, also after a failure.

## Flags

- `--keep`: do not delete the folder. The path is printed (`dir` in JSON). Delete it yourself.
- `--json`: one object with `schema`, `ok`, `blocked`, `kept`, `dir` (only with `--keep`), `millis` and `steps` (`name`, `ok`, `detail`).

Exit code 0 means the leak was blocked. 1 means a step failed. 2 means the leak was not blocked.

## Limits

- It calls `guard check` directly. It does not run `git commit`, so it does not prove that the installed hook fires on your machine. Use `git incognito doctor` for that.
- It needs git 2.42 or newer, like every command.

## Record a GIF

`scripts/demo.tape` is a [vhs](https://github.com/charmbracelet/vhs) script. vhs is not needed to use git-incognito. To render the GIF:

```sh
brew install vhs   # or see the vhs README
vhs scripts/demo.tape   # writes docs/assets/demo.gif
```
