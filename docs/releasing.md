# Releasing

git-incognito ships prebuilt binaries, so users never need Go. Versioning is automated, but a human always decides when a release happens.

## How versioning works

Commits and PR titles follow Conventional Commits (`feat`, `fix`, `perf`, `refactor`, `docs`, `test`, `chore`). The `pr-title` workflow checks PR titles.

1. Every push to `main` runs `release-please`. It reads the commits since the last release and opens (or updates) one release PR. That PR holds the next version in `.release-please-manifest.json` and the generated `CHANGELOG.md` entry.
2. Nothing is tagged and nothing is published at this point.
3. When a maintainer merges the release PR, release-please creates the `vX.Y.Z` tag and a GitHub release.
4. The same workflow run then calls `release.yml`, which runs GoReleaser: archives, packages, checksums, SBOMs, cosign signature and provenance attestation. The Homebrew formula and Scoop manifest are uploaded only when `HOMEBREW_TAP_DEPLOY_KEY` exists.

Everything uses the default `GITHUB_TOKEN`. A tag created with that token does not start other workflows, which is why the publish runs inside the release-please run instead of waiting for a tag event.

While the version is below 1.0, a breaking change or a `feat` bumps the minor version and a `fix` bumps the patch version. Use a `Release-As: X.Y.Z` footer in a commit to force an exact version.

## The human gate

The pipeline stays inert until a person acts:

- The release PR is only a proposal. Merging it is the approval.
- `release.yml` publishes only when release-please calls it with a new tag or when a person pushes a `v*` tag. A manual run (workflow_dispatch) is a dry run (snapshot, no publish, no signing) unless you set `publish` and start the run on a `v*` tag ref.
- The `publish` job uses the `release` environment. Add required reviewers to that environment for a second approval.
- Every pull request runs `goreleaser check`, a snapshot build and the installer test, so the pipeline is verified continuously without releasing.

## Repository secrets and settings

No secret is needed for the archives, deb, rpm, checksums and signatures. The releases so far shipped with none. Homebrew and Scoop need `HOMEBREW_TAP_DEPLOY_KEY`, an SSH deploy key that can write only to the tap repository. npm uses trusted publishing, set up once with `scripts/setup-npm.sh` (see [npm.md](npm.md)).

| Name | Used by | Purpose |
| --- | --- | --- |
| `HOMEBREW_TAP_DEPLOY_KEY` | release (publish job) | Optional. Private half of an SSH deploy key with write access to the tap repository (`glincker/homebrew-tap`) only. When it is set, the Homebrew formula and the Scoop manifest (under `bucket/`) are uploaded; when it is missing, both uploads are skipped and the release still succeeds. Add it later to turn the tap on. |

Settings: enable "Allow GitHub Actions to create and approve pull requests" for release-please, and create the `release` environment. Pull requests opened with the default token do not start the `ci` workflow by themselves, so the release job runs `go vet` and `go test` before it publishes.

## Dry run locally

```sh
goreleaser check
goreleaser release --snapshot --clean --skip=publish,sign,sbom
scripts/test-install.sh dist
```

`dist/` is ignored by git. Snapshot builds carry a `SNAPSHOT` version and never upload anything. Drop `sbom` from `--skip` if `syft` is installed.

## Verify a download

Replace `X.Y.Z` with the release version and pick your platform archive.

```sh
# 1. Checksum
sha256sum -c --ignore-missing checksums.txt          # macOS: shasum -a 256 -c --ignore-missing checksums.txt

# 2. Signature of the checksum file (keyless cosign)
cosign verify-blob checksums.txt \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/glincker/git-incognito/\.github/workflows/release\.yml@refs/(tags/v|heads/main)' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com

# 3. Build provenance attestation
gh attestation verify git-incognito_X.Y.Z_linux_amd64.tar.gz --repo glincker/git-incognito
```

`install.sh` always checks the sha256 and also checks the cosign signature when `cosign` is installed.

## GitHub Action

The repository root holds a composite action that installs a verified release into a temporary directory, adds it to `PATH` and runs one command, so CI needs no Go toolchain.

```yaml
- uses: glincker/git-incognito@vX.Y.Z
  with:
    version: latest
    command: guard
    args: check --range origin/main..HEAD
```

Pin the action to a release tag (replace `vX.Y.Z`). Inputs: `version` (default `latest`, or a tag such as `v0.6.0`), `command` (one word, default `version`) and `args` (split on spaces). It runs on Linux and macOS runners, checks the sha256 like `install.sh` and fails the step if the command fails. The `action` job in `ci` tests it against the snapshot build served on loopback.

## Supported platforms

| OS | Architectures | Status |
| --- | --- | --- |
| Linux | amd64, arm64 | supported |
| macOS | amd64, arm64 | supported |
| Windows | amd64, arm64 | amd64 beta (short suite in CI), arm64 untested |

## Install matrix (copy for the README)

| Method | Command |
| --- | --- |
| Shell script (macOS, Linux) | `curl -fsSL https://raw.githubusercontent.com/glincker/git-incognito/main/install.sh \| sh` |
| Debian, Ubuntu | download the `.deb` from the releases page, then `sudo dpkg -i git-incognito_*.deb` |
| Fedora, RHEL | download the `.rpm`, then `sudo rpm -i git-incognito_*.rpm` |
| Manual | download the archive for your platform, verify it, put `git-incognito` on your `PATH` |

Live today: all four rows above, plus npm, pnpm, Yarn and Bun (`npm i -g git-incognito`, `pnpm add -g git-incognito`, `yarn global add git-incognito`, `bun add -g git-incognito`). Not live yet:

| Method | Command | Unblocked by |
| --- | --- | --- |
| Homebrew | `brew install glincker/tap/git-incognito` | `HOMEBREW_TAP_DEPLOY_KEY` repository secret |
| Scoop (Windows, experimental) | `scoop bucket add glincker https://github.com/glincker/homebrew-tap` then `scoop install git-incognito` | same secret |

Installer options: `--version vX.Y.Z` (or `GIT_INCOGNITO_VERSION`), `--dry-run`, `--uninstall`, `INSTALL_DIR` (default `~/.local/bin`). It never uses sudo unless you pass `--sudo`. The `git-incognitor` alias is created as a symlink.

## Upgrading

`git incognito upgrade` fetches the latest release, verifies the sha256 and replaces the binary atomically. `--check` only reports, `--json` gives machine output. When the binary comes from Homebrew, Scoop, npm or a deb or rpm package, it refuses and prints the package manager command instead.
