# Reliability

## Crash safety

git-incognito keeps small state files: the project registry, the guard index and its key, the policy digest, the canary registry, and the hidden-file lists. A power cut or a killed process must not leave one of them half written.

Every one of these files is written the same way:

1. Write the new contents to a temp file in the same folder.
2. Flush the temp file to disk (`fsync`).
3. Rename it over the old file. A rename replaces the file in one step.
4. Flush the folder, so the rename itself survives a power cut.

If the process dies at any point before step 3, the old file is still there, unchanged. A stray `.name.tmp-*` file can remain after a hard kill. It is harmless and the next write does not trip over it.

Files are created with the exact mode they ask for (0600 for keys and the guard index). If the path is a symlink, the link is replaced and its target is never written.

### Locks

Two processes that start at the same time (two first runs, a hook and a manual command) can no longer race:

- The guard key is created under a lock with an exclusive create. Every process ends up with the same key. A key file that is damaged (wrong length or not hex) is replaced.
- The audit log uses the same lock for its appends.

The lock is `flock` on macOS and Linux and `LockFileEx` on Windows. The operating system drops it when the process dies, so a crashed owner never blocks anyone and nothing is ever taken over. A live owner is never displaced: a second process waits (10 seconds by default) and then fails with a message that names the owner's process id.

The `.lock` files stay on disk. That is on purpose: deleting a lock file while someone waits on it would let two processes lock two different files.

### Interrupts

Ctrl-C and SIGTERM do not kill a guard command in the middle of a write. The guard key, the guard index and the diff scan run under a signal-aware context: a command that is waiting for a lock stops with `context canceled`, and a running `git` child is killed and reaped. A file is either replaced whole or left alone, as described above.

### Index refresh lock

`guard check`, `guard index` and the hooks rebuild the guard index when the notes changed. The rebuild now runs under `<index>.json.lock`. A second process waits, then finds the fresh index and does not build another one. The lock is held only for the rebuild, never for the scan.

### Diff scan fails closed

The scan of staged changes and of commit ranges reads `git` output as a stream (stdout only, so git warnings never mix into the diff). It runs `git diff` or `git show` with `--text` and `--no-textconv`. `--text` makes git show files it thinks are binary, and `--no-textconv` stops a configured filter from rewriting the text before it is scanned.

Any problem is an error, never a clean result: git exits non-zero, git cannot start, the scan is interrupted, or the diff is larger than `GITINCOGNITO_GUARD_DIFF_MAX_BYTES` (default 268435456). The command exits 1 with `diff scan failed, blocking`, and the commit or push is stopped.

```
$ GITINCOGNITO_GUARD_DIFF_MAX_BYTES=5 git-incognito guard check --staged
error: diff scan failed, blocking: diff is larger than the scan limit (GITINCOGNITO_GUARD_DIFF_MAX_BYTES)
```

### Limits

- Locks cover the guard key, the guard index rebuild and the audit log. The registry and the other files are written atomically, but two commands that each load, change and save the registry at the same moment can still overwrite each other's change. The last writer wins, and the file is never torn.
- Atomic means whole-file. Note contents in the store and the sync merge are not covered by this page.
- Some network and FAT file systems do not support folder sync or reliable locking. Writes still work, but the guarantees are weaker there.
- A rename cannot protect against a disk that lies about `fsync`.

## Interrupted merges

A sync or pull that diverges from the remote runs a tree merge and then a block merge of each note. If the process dies in the middle (power loss, `kill -9`, closed lid), the notes checkout is left with a half finished merge.

Before the merge starts, git-incognito writes a small journal inside the checkout's own git directory (`gi-merge-journal.json`). It holds the commit before the merge, the remote commit and a phase. It is never in the notes tree, so it is never committed or pushed. It contains no note text.

Your local edits are committed before any merge starts, so they are always in a commit. The next sync or pull reads the journal and acts on the phase:

| State found | Action | Shown as |
| --- | --- | --- |
| Journal, no merge in progress | The merge never started or had already committed. Journal removed. | nothing |
| Phase `merging`, merge in progress | The tool died while resolving. The merge is aborted back to the recorded commit and run again from scratch. | `recovered=rolled-back` |
| Phase `conflict`, merge in progress | The tool finished and left conflicts for you. Nothing is aborted. Fix the files and run `git-incognito sync --resolve`. | `pulled=conflict` |

If the rollback cannot complete, or lands on a commit other than the recorded one, the sync stops with an error and leaves the checkout alone.

A crashed sync also used to hold the project lock until it went stale (300 seconds by default). The lock file records the process id, and a lock whose process no longer exists is now taken over at once on macOS and Linux. On Windows the age rule still applies.

Worktree registrations are never pruned by git-incognito any more. When it adds a notes checkout at a path that has a stale registration (the folder was deleted), it overrides that one entry with `git worktree add -f`. Other worktrees, including ones it did not create, are left as they are.

Real run: the process is killed with exit 137 right after the merge starts, then the next sync recovers.

```
$ GITINCOGNITO_FAILPOINT=after-merge-start git-incognito sync --pull; echo "exit=$?"
exit=137
$ git -C .incognito status --short
UU note.md
$ git-incognito sync --pull
p: committed=false pushed=true pulled=merged recovered=rolled-back
```

Both the remote edit and the local edit are in `note.md` afterwards, and the private note is committed.

Limits:

- The journal covers the merge. Plain `git` commands you run in the checkout are not journaled.
- A rollback discards nothing committed, but it does redo the block merge, so any copy files made by the interrupted run are recreated by the new one.
- Tests kill the process at three points (`after-journal`, `after-merge-start`, `after-resolve`) with the `GITINCOGNITO_FAILPOINT` variable. It does nothing unless set, and you should not set it.
