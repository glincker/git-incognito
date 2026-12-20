# Contributing

Thanks for helping. Read this once, then open a pull request.

## Setup

You need Go (the version in `go.mod`) and git.

```sh
git clone https://github.com/glincker/git-incognito.git
cd git-incognito
go vet ./... && go test ./...
```

Run both before every commit. Shell scripts are checked with `shellcheck install.sh scripts/*.sh`.

## Layout

| Path | Purpose |
| --- | --- |
| `cmd/` | Entry points (`git-incognito` and the `git-incognitor` alias) |
| `internal/cli` | Commands and flags |
| `internal/guard` | Pre-push leak guard |
| `internal/adapter` | Adapters for AI tool file layouts |
| `internal/mcp` | MCP server |
| `internal/git`, `store`, `syncer`, `registry`, `project`, `ignore`, `provider` | Core building blocks |
| `docs/` | Guides and the spec |

## Commits and pull requests

Titles and commits follow Conventional Commits: `type: description`, where type is one of
`feat`, `fix`, `perf`, `refactor`, `docs`, `test`, `chore`. The `pr-title` check enforces it
and release notes are generated from it. Keep a pull request to one complete change with its
tests and docs. No dashes as punctuation in code, comments or docs: use commas, periods or colons.

## Safety invariants

These must never be weakened:

- Never write tracked project files.
- Never force push and never delete branches.
- Refuse a notes remote equal to a project remote.
- `adopt` removes originals only after a verified push.
- Never follow symlinks out of the project.
- Every command accepts `--json` with a stable schema. Exit codes: 0 ok, 1 error, 2 unsafe state needing a human.

## Tests

Use temp dirs and local bare remotes only. No network, no real remotes, no secrets, no
personal paths or hostnames in fixtures. Prefer the standard library. Do not edit a test just to
make it pass.

To check the installers without publishing anything, run `goreleaser release --snapshot --clean --skip=publish,sign,sbom`
and then `scripts/test-install.sh dist`. It serves the snapshot from a local server and checks
`install.sh`, the checksum failure case and an offline `npm install` of the packed npm tarballs.
CI runs the same script in the `release-check` job.

## Releases

Releases are automated but a maintainer decides when one happens. Merging the release PR
creates the tag and the pipeline publishes. Contributors never tag or release. Details are in
[docs/releasing.md](docs/releasing.md).
