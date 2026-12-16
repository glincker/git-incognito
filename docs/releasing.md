# Releasing

git-incognito ships prebuilt binaries, so users never need Go. Versioning is automated, but a human always decides when a release happens.

## How versioning works

Commits and PR titles follow Conventional Commits (`feat`, `fix`, `perf`, `refactor`, `docs`, `test`, `chore`). The `pr-title` workflow checks PR titles.

1. Every push to `main` runs `release-please`. It reads the commits since the last release and opens (or updates) one release PR. That PR holds the next version in `.release-please-manifest.json` and the generated `CHANGELOG.md` entry.
2. Nothing is tagged and nothing is published at this point.
3. When a maintainer merges the release PR, release-please creates the `vX.Y.Z` tag and a GitHub release.
4. The tag triggers `release.yml`, which runs GoReleaser: archives, packages, checksums, SBOMs, cosign signature, provenance attestation, the Homebrew formula and the Scoop manifest.

While the version is below 1.0, a breaking change or a `feat` bumps the minor version and a `fix` bumps the patch version. Use a `Release-As: X.Y.Z` footer in a commit to force an exact version.

## The human gate

The pipeline stays inert until a person acts:

- The release PR is only a proposal. Merging it is the approval.
- `release.yml` publishes only on a pushed `v*` tag. A manual run (workflow_dispatch) is a dry run (snapshot, no publish, no signing) unless you set `publish` and start the run on a `v*` tag ref.
- The `publish` job uses the `release` environment. Add required reviewers to that environment for a second approval.
- Every pull request runs `goreleaser check`, a snapshot build and the installer test, so the pipeline is verified continuously without releasing.

## Repository secrets and settings

Names only, set them in the repository settings:

| Name | Used by | Purpose |
| --- | --- | --- |
| `RELEASE_PLEASE_TOKEN` | release-please | Token that can open PRs and create tags. Needed so the tag it creates triggers `release.yml` (events from the default `GITHUB_TOKEN` do not start other workflows). Optional but required for hands-off tagging. |
| `HOMEBREW_TAP_TOKEN` | release (publish job) | Token with write access to the tap repository (`glincker/homebrew-tap`). It also receives the Scoop manifest under `bucket/`. |

Also enable "Allow GitHub Actions to create and approve pull requests" for release-please, and create the `release` environment.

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
  --certificate checksums.txt.pem --signature checksums.txt.sig \
  --certificate-identity-regexp '^https://github.com/glincker/git-incognito/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com

# 3. Build provenance attestation
gh attestation verify git-incognito_X.Y.Z_linux_amd64.tar.gz --repo glincker/git-incognito
```

`install.sh` always checks the sha256 and also checks the cosign signature when `cosign` is installed.

## Supported platforms

| OS | Architectures | Status |
| --- | --- | --- |
| Linux | amd64, arm64 | supported |
| macOS | amd64, arm64 | supported |
| Windows | amd64, arm64 | experimental, untested |

## Install matrix (copy for the README)

| Method | Command |
| --- | --- |
| Shell script (macOS, Linux) | `curl -fsSL https://raw.githubusercontent.com/glincker/git-incognito/main/install.sh \| sh` |
| Homebrew | `brew install glincker/tap/git-incognito` |
| Scoop (Windows, experimental) | `scoop bucket add glincker https://github.com/glincker/homebrew-tap` then `scoop install git-incognito` |
| Debian, Ubuntu | download the `.deb` from the releases page, then `sudo dpkg -i git-incognito_*.deb` |
| Fedora, RHEL | download the `.rpm`, then `sudo rpm -i git-incognito_*.rpm` |
| Manual | download the archive for your platform, verify it, put `git-incognito` on your `PATH` |

Installer options: `--version vX.Y.Z` (or `GIT_INCOGNITO_VERSION`), `--dry-run`, `--uninstall`, `INSTALL_DIR` (default `~/.local/bin`). It never uses sudo unless you pass `--sudo`. The `git-incognitor` alias is created as a symlink.

## Upgrading

`git incognito upgrade` fetches the latest release, verifies the sha256 and replaces the binary atomically. `--check` only reports, `--json` gives machine output. When the binary comes from Homebrew, Scoop or a deb or rpm package, it refuses and prints the package manager command instead.
