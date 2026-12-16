# Format versions and migrations

git-incognito keeps a few files on disk. Each one has a format version. This page says what happens when the version in a file and the version your build reads do not match.

## Rules

- A file from a newer build is refused with a message that says to upgrade. It is never rewritten.
- A file from an older build is moved forward one version at a time. A backup copy is written first, then the new file replaces the old one atomically.
- Backups sit next to the file as `<name>.bak-v<old version>` (mode 0600). A second backup of the same version gets a `.1`, `.2` suffix.
- A file with no version reads as version 0 and is migrated to 1.

## Formats

| Format | File | Current | Migrated by `--apply` |
| --- | --- | --- | --- |
| registry | `store/registry.yml` | 1 | yes |
| space-manifest | `.space.toml` and the sealed `space.toml` | 1 | yes |
| guard-index | `guard/<project>.json` | 2 | no, the guard rebuilds a stale index on refresh |
| audit-log | `state/<project>.audit.jsonl` | 1 | no, rewriting a line would break the hash chain |

The policy file already carries a `schema` key and is refused when it is newer. `git incognito lint` checks it.

## Commands

```
git incognito migrate --check [--json]
git incognito migrate --apply [--json]
```

`--check` changes nothing. `--apply` migrates what it can. Both exit 2 when a file is newer than this build or cannot be read. The output lists paths and versions only, never note contents.

Real run on a registry with no version:

```
$ git incognito migrate --check
registry        old     v0 (build reads v1)  /tmp/h/store/registry.yml
guard-index     old     v1 (build reads v2)  /tmp/h/guard/demo.json
  stale index, the next guard refresh rebuilds it
2 file(s), 2 need migration, 0 failed

$ git incognito migrate --apply
registry        ok      v1 (build reads v1)  /tmp/h/store/registry.yml
  migrated, backup: /tmp/h/store/registry.yml.bak-v0
...

$ git incognito migrate --check     # after the file was replaced with version: 9
registry        newer   v9 (build reads v1)  /tmp/h/store/registry.yml
  written by a newer git-incognito (format 9, this build reads 1); upgrade, file left untouched
2 file(s), 1 need migration, 1 failed
exit 2
```

## Known limits

- The guard index, its params and the audit log are checked, not rewritten. The guard code still rebuilds a stale index itself, and today it does that for a newer index too.
- Audit logs have no header yet. A first line `{"format":"git-incognito-audit","version":N}` is understood by `migrate --check`, but the audit commands do not write or read it.
- The policy digest is computed, not stored, so it has no file to version.
- Space manifests are found through registered projects (`<project>/.incognito/spaces` and `sealed`).
- `--apply` leaves a `<name>.migrate.lock` file next to the migrated file.
