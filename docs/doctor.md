# doctor --fix

`git incognito doctor` reports problems. `git incognito doctor --fix` repairs the ones that are safe to repair. Plain `doctor` is unchanged and read only.

```
git incognito doctor --fix --dry-run   # show the plan, change nothing
git incognito doctor --fix             # apply it
git incognito doctor --fix --json      # {"dry_run":false,"fixes":[...],"checks":[...]}
```

`--fix` on its own applies the repairs. Add `--dry-run` to see them first.

## What it repairs

| Problem | Repair |
| --- | --- |
| Guard index missing, stale or corrupt | Rebuilt from the notes (keyed unless `GITINCOGNITO_GUARD_KEYED=0`). |
| Guard hooks missing or old | Reinstalled with the same installer as `guard install`. |
| `.incognito/` missing from the shared `info/exclude` | Line added. |
| Merge journal left by a crashed sync, no merge running | Removed. A journal with a live merge is only reported. |
| Sync lock whose process is gone or older than `GITINCOGNITO_SYNC_LOCK_STALE_SECS` | Removed. |

## What it only reports

- A registry entry whose project folder is missing. Nothing is deleted.
- Notes or `CLAUDE.local.md` tracked by the project repo. Untrack them yourself.
- A merge in progress.
- A git version below the minimum.

## Safety

- Notes are never deleted or edited.
- Before a file is replaced or removed it is copied to `<home>/doctor-backups/<timestamp>/<project>/` (directories 0700, files 0600). Symlinks are not followed.
- If a backup fails, that repair is skipped.
- Running it twice changes nothing the second time.

## Example

A project whose exclude line was removed, with no hooks and no index:

```
$ git incognito doctor
[fail] proj excluded .incognito/ missing from the shared info/exclude
error: doctor found 1 problem(s)
$ git incognito doctor --fix --dry-run
[planned] proj excluded add .incognito/ to the shared info/exclude
[planned] proj guard-hooks reinstall the pre-commit and pre-push guards
[planned] proj guard-index rebuild the fingerprint index
dry run: nothing was changed, run: git incognito doctor --fix
$ git incognito doctor --fix
[applied] proj excluded add .incognito/ to the shared info/exclude (backup: <home>/doctor-backups/20261216T231804Z/proj/info-exclude)
[applied] proj guard-hooks reinstall the pre-commit and pre-push guards
[applied] proj guard-index rebuild the fingerprint index
$ git incognito doctor --fix
nothing to fix
```

## Exit codes

0 when every repair worked and no failing check remains. 1 when a repair failed. 2 when a failing check remains that needs a human (see the list above).

## Limits

Only the notes checkouts listed in the registry are examined. Index lock files are kernel locks and never block, so they are left alone.
