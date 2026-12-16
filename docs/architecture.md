# Architecture

git-incognito is one Go binary that shells out to `git`. It keeps a private store repo and shows part of it as a hidden `.incognito/` folder in each project.

## Components

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="assets/architecture-dark.svg"><img src="assets/architecture-light.svg" alt="Layered view: the CLI calls the store, registry, syncer, guard, adapters and mcp services. They work through git and the filesystem and reach the project remote and your private remote. An invariants strip lists the safety rules." width="900"></picture></p>

```mermaid
flowchart TB
  CLI[CLI commands] --> Core
  subgraph Core[core]
    Project[Project links]
    Registry[Registry file]
    Store[Private store]
    Syncer[Sync and restore]
  end
  Core --> Backends[Any git remote]
  Guard[Leak guard] --> Project
  Adapters[AI adapters] --> Project
  MCP[MCP server] --> Project
  Plugins[Plugins, planned] -.-> Adapters
```

- **core / project:** creates the branch and worktree, writes `.git/info/exclude` and the `CLAUDE.local.md` pointer.
- **store:** one repo at `~/.incognito/store`, one orphan branch per project (`proj/<name>`). A project may use a dedicated repo instead.
- **registry:** `registry.yml` on the store's `main`, listing project name, path, store kind and branch. `restore` rebuilds everything from it.
- **syncer:** commits and pushes notes, never force-pushes. `restore` recreates the store, worktrees and excludes on a new machine.
- **backends:** plain `git` remotes. No provider API needed.
- **guard:** path rules, block words and content fingerprints, run by pre-commit and pre-push hooks. See [guard.md](guard.md).
- **adapters:** give prompts, skills and rules to AI tools. See [adapters.md](adapters.md).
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

The same picture as [assets/how-it-works-light.svg](assets/how-it-works-light.svg), as Mermaid.

```mermaid
flowchart LR
  subgraph A[Your laptop]
    W["Your repo"]
    I[".incognito/"]
    X["Exclude file"]
    S[("Private store")]
    W --- I
    X -. hides .-> I
    I <--> S
  end
  PRIV[("Private remote")]
  PUB[("Public remote")]
  subgraph B[New laptop]
    S2[("Store clone")]
    I2[".incognito/ restored"]
    S2 --> I2
  end
  S -- sync --> PRIV
  PRIV -- restore --> S2
  W -- "code only" --> G{{"Leak guard"}}
  G -. "blocks private files" .-x PUB
```
