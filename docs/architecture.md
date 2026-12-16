# Architecture

git-incognito is a single Go binary that shells out to `git`. It manages a private store repo and exposes parts of it as a hidden `.incognito/` folder inside each project.

## Components

```mermaid
flowchart TB
  CLI[CLI commands] --> Core
  subgraph Core[core]
    Project[project: link, adopt, unlink]
    Registry[registry: registry.yml]
    Store[store: private repo, one branch per project]
    Syncer[syncer: commit and push, restore]
  end
  Core --> Backends[git backends: any remote]
  Guard["guard: check, index, install"] --> Project
  Adapters["adapters: AI tool file layouts"] --> Project
  MCP["mcp: stdio server for notes"] --> Project
  Plugins["external plugins (planned)"] -.-> Adapters
```

- **core / project:** creates the branch and worktree, writes `.git/info/exclude` and the `CLAUDE.local.md` pointer.
- **store:** one repo at `~/.incognito/store`, one orphan branch per project (`proj/<name>`). A project may use a dedicated repo instead.
- **registry:** `registry.yml` on the store's `main`, listing project name, path, store kind and branch. `restore` rebuilds everything from it.
- **syncer:** commits and pushes notes, never force-pushes. `restore` recreates the store, worktrees and excludes on a new machine.
- **backends:** plain `git` remotes. No provider API is required.
- **guard:** path rules, block words and content fingerprints, run by pre-commit and pre-push hooks. See [guard.md](guard.md).
- **adapters:** expose prompts, skills and rules to AI tools. See [adapters.md](adapters.md).
- **mcp:** a stdio Model Context Protocol server, read-only by default. See [mcp.md](mcp.md).
- **external plugins (planned):** not implemented.

## Safety invariants

- Never write a tracked project file.
- Never force-push and never delete branches.
- Refuse a notes remote equal to any project remote.
- `adopt` removes originals only after a verified push.
- Refuse to follow symlinks out of the project.
- Every command supports `--json`; exit code 2 means unsafe state needing a human.

See [v0-spec.md](v0-spec.md) for command details.

## Data flow

The same picture as [assets/how-it-works.svg](assets/how-it-works.svg), as text-friendly Mermaid.

```mermaid
flowchart LR
  subgraph A[Machine A]
    W["Public repo working tree"]
    I[".incognito/ (untracked)"]
    X[".git/info/exclude (shield)"]
    S[("Private store<br/>common repo, or dedicated repo")]
    W --- I
    X -. hides .-> I
    I <-- worktree --> S
  end
  PRIV[("Your private remote")]
  PUB[("Public remote")]
  subgraph B[Machine B]
    S2[("Store clone")]
    I2[".incognito/ restored"]
    S2 --> I2
  end
  S -- sync --> PRIV
  PRIV -- restore --> S2
  W -- "git push (tracked code only)" --> G{{"Leak guard"}}
  G -. "private paths blocked" .-x PUB
```
