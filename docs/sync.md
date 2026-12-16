# Sync notes across machines

Run `git incognito sync` on each machine. It pulls what the other machine pushed, merges it with your edits, then pushes. Neither side loses text.

## The normal flow

1. Machine A edits notes and runs `sync`. The notes branch goes to your private remote.
2. Machine B runs `sync` (or `pull`). It fetches the branch and fast-forwards.
3. If both machines edited since the last sync, B merges the two histories and pushes the result.

`sync` never force-pushes and never rewrites history. Both sides stay in the log.

## Commands

| Command | What it does |
| --- | --- |
| `pull [--all] [--dry-run]` | Fetch and merge remote notes. Never pushes. Uncommitted edits are committed first. |
| `sync [--pull=false] [--resolve]` | Commit, pull, push. Pull is on by default. |
| `status` | Per project: ahead, behind, diverged, and conflicts with their paths. |

`pull --dry-run` fetches but changes no notes. It reports what would happen and which files both sides changed.

## How text files merge

Markdown and text files are split into blocks: a heading, a paragraph or a fenced code block. The three-way merge compares blocks, not lines.

- Edits to different blocks combine.
- Edits to the same block become a conflict. The file keeps both versions.

## What a conflict looks like

```
<<<<<<< local
Beta, as edited on this machine.
=======
Beta, as edited on the other machine.
>>>>>>> remote
```

`sync` and `pull` exit with code 2. `status` shows `conflicts: 1` and the path. Other files merged already.

To finish:

1. Edit the file. Keep what you want and delete the marker lines.
2. Run `git incognito sync --resolve`. A plain `sync` does the same.

## Other cases

| Case | Result |
| --- | --- |
| One side deletes a file, the other edits it | The edited file stays. The output lists it as `kept-edit-over-delete`. |
| Rename on one side, edit on the other | Git follows the rename and the edit lands in the new name. |
| Binary file changed on both sides | Both copies stay. The other machine's copy gets a suffix, like `photo.remote-1a2b3c4d.png`. Delete the one you do not want. |
| File over the size limit | Handled like a binary file. |

## Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `GITINCOGNITO_SYNC_PULL` | on | Set `0` to make `sync` skip the pull. |
| `GITINCOGNITO_SYNC_LOCK_WAIT_SECS` | 10 | How long a second sync waits for the first. |
| `GITINCOGNITO_SYNC_LOCK_STALE_SECS` | 300 | Age after which a lock file counts as abandoned. |
| `GITINCOGNITO_SYNC_MERGE_MAX_BYTES` | 1048576 | Largest file the block merge reads. |
| `GITINCOGNITO_SYNC_MERGE_MAX_BLOCKS` | 2000 | Most blocks per file before it is kept as two copies. |

## Limits

- Sync is not real time. Changes move when someone runs `sync` or a hook does.
- Binary files are never merged, only kept side by side.
- Two edits inside one paragraph conflict even when they touch different lines.
