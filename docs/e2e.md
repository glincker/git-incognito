# End-to-end tests

The `e2e` package runs the compiled `git-incognito` binary against temporary git repositories and a checked-in fixture project. It tests the whole contract around the binary, not Go functions in isolation.

```sh
go test ./e2e -count=1
```

The suite uses `e2e/testdata/hello-project` instead of downloading a repository: a small Go hello world with a tracked team `AGENTS.md`. Tests copy it into a fresh temp directory, initialise git, and point `HOME`, XDG directories and git config at isolated temp paths. Nothing touches your real notes, hooks or tool configuration, and the default suite uses no network.

## What runs by default

### Fixture and core lifecycle

`TestCorePrivateLifecycle` drives the real binary through:

1. `init --remote` against a local bare remote and `link --guard`.
2. A private note, `sync`, and checks that the branch and note reached the bare remote.
3. `status --json`.
4. `mcp serve` reading the note through `notes_read`.
5. A copied private paragraph in a tracked file: `guard check --staged --json` reports a fingerprint finding without repeating the note text, and the installed pre-commit hook blocks `git commit`.
6. `doctor --json` for guard, exclude and adapter checks after clearing the leak.

`TestCoreRestoreFromPrivateRemote` deletes the local home and project checkout, recreates the project path, runs `restore --all --remote`, and checks that the private note and clean status come back.

### Adapter contract matrix

`TestAdapterContractMatrix` discovers every built-in adapter, including experimental ones, from `adapters list --json`. For each adapter it checks:

- apply creates the target and writes readable content;
- generated files and links are ignored through `.git/info/exclude`, and the project stays clean;
- the tracked team `AGENTS.md` stays byte-for-byte unchanged;
- a second apply is a no-op (`unchanged`);
- `remove` deletes managed links and generated files, keeps unmanaged siblings, keeps a hand-edited generated file, and strips only the managed block while preserving user text;
- a tracked target stops apply with exit code 2 and is untouched;
- an unmanaged existing target stops apply with exit code 2 and is untouched, with no partial writes.

`TestAllAdaptersCoexist` applies every adapter to one fixture, checks the combined output and status, then removes all of them. `TestDefaultApplyUsesOnlyStableAdapters` checks that an apply without `--tool` selects only stable adapters and never experimental ones.

Adapters that use symlinks skip when the platform cannot create them, like the unit tests.

## What this does not cover

- GUI and plugin-only clients (Cursor, Windsurf, VS Code Copilot, Cline, Roo Code, Kilo Code, Junie, Kiro, Amazon Q Developer, Augment, Zed, Continue) are covered by the adapter contract matrix and the unit tests, not by launching the client. See [compatibility.md](compatibility.md) for what is known about each one.
- The suite does not launch real AI clients yet. Their file layouts are covered by the adapter contract matrix and unit tests.
