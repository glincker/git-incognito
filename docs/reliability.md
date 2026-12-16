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

### Limits

- Locks cover the guard key and the audit log. The registry and the other files are written atomically, but two commands that each load, change and save the registry at the same moment can still overwrite each other's change. The last writer wins, and the file is never torn.
- Atomic means whole-file. Note contents in the store and the sync merge are not covered by this page.
- Some network and FAT file systems do not support folder sync or reliable locking. Writes still work, but the guarantees are weaker there.
- A rename cannot protect against a disk that lies about `fsync`.
