# npm distribution

Status: not published yet. The packages below do not exist on the registry until the owner runs `scripts/setup-npm.sh` (see One-time owner setup) and a release goes out. Use the install script until then.

Once published, `npm i -g git-incognito` and `npx git-incognito` install the prebuilt Go binary. Users need no Go toolchain.

## How it works

- `git-incognito` is a small main package with two JS shims (`git-incognito` and the legacy alias `git-incognitor`).
- The binaries live in six platform packages, listed as `optionalDependencies` of the main package: `git-incognito-{darwin,linux,win32}-{x64,arm64}`. npm installs only the one matching `os` and `cpu`.
- The shim finds the package, runs the binary with inherited stdio and passes the exit code through. There is no postinstall step and no download at install time, so `--ignore-scripts` works. This is the same layout esbuild and biome use.
- `scripts/build-npm.mjs` builds all package directories from the GoReleaser archives. `--dry-run` runs `npm pack --dry-run` on each and prints sizes.
- The `npm` job in `.github/workflows/release.yml` runs after a real publish. It downloads the release archives, builds the packages and runs `scripts/publish-npm.sh`: platform packages first, main last, versions that already exist are skipped. No `NPM_TOKEN` is used.
- A manual dispatch only runs the build dry run.

## One-time owner setup, in order

1. Enable 2FA on your npm account and run `npm login`.
2. Run `sh scripts/setup-npm.sh --dry-run`, read the plan, then `sh scripts/setup-npm.sh`.
3. It publishes a `0.0.0` placeholder for each free package name (only after you type a confirmation), because a trusted publisher can only be attached to an existing package.
4. It registers the trusted publisher for all 7 packages: repository `glincker/git-incognito`, workflow `release-please.yml`, environment `release`. With npm 11.15 or newer it uses `npm trust github`. Otherwise it prints the fields to enter under each package's Settings, Trusted publishing page.
5. Merge the release PR within 2 days. A new trusted publisher configuration expires if no publish succeeds in that time.

Why `release-please.yml`: release-please calls `release.yml` as a reusable workflow, and npm validates the calling workflow name. If you push a `v*` tag by hand, `release.yml` is the caller and the npm job will be refused. Publish from the release PR path. If your npm CLI sees this differently, set `TRUST_WORKFLOW` and re-run the script.

## Package names

Platform packages are unscoped (`git-incognito-linux-x64` and so on) so no npm organization is needed. At the time of writing all 7 names returned 404 on the registry. Whether the `@glincker` org exists could not be checked without a login. A scoped layout would need that org created first.

## Verify provenance

- `npm audit signatures` in a project that installed the package reports verified registry signatures and attestations.
- The package page on npmjs.com shows a provenance badge linking to the build run.

## Upgrades

After the first publish, run `npm i -g git-incognito@latest`. All platform packages share the main package version, pinned exactly in `optionalDependencies`, so they always move together.

## Limits

- Windows builds are untested. The packages exist but are not a support claim.
- No postinstall: if you install with `--omit=optional`, the shim prints a clear error naming the missing platform package.
- Unsupported platforms (for example linux on riscv) get an error pointing to the release downloads.
- Trusted publishing works only from GitHub-hosted runners.

## Troubleshooting

- `E404` or `ENEEDAUTH` on publish: the trusted publisher is missing, mismatched (workflow file, environment, repository) or expired. List it with `npm trust list <package>`, then revoke and re-create.
- npm does not validate the configuration when you save it. Errors show only at publish time.
- `repository.url` in each package.json must match `github.com/glincker/git-incognito` exactly.
- Re-running the job is safe: published versions are skipped.

## Sources

- https://docs.npmjs.com/trusted-publishers
- https://docs.npmjs.com/cli/v11/commands/npm-trust
- https://docs.npmjs.com/generating-provenance-statements
- https://esbuild.github.io/getting-started/#install-esbuild
