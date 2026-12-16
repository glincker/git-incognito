# Encrypted spaces

A space is a folder of notes you share with a few teammates through the private remote. The remote and its host never see clear text: only age-encrypted files are committed.

Status: MVP. Read "What it does not do" before you rely on it.

## What it protects

- Someone with read access to the private remote (a host admin, a leaked deploy token, a backup) cannot read the notes in a space.
- A teammate not listed as a recipient cannot read them either, even if they can clone the repo.
- Clear text never enters the synced git history. `git incognito sync` stages notes with `git add -A`, so the clear folder is excluded from that tree, and `space doctor` checks it.

## What it does not do

- No forward secrecy. Anyone who ever held a recipient key and pulled the repo can decrypt every version they pulled, forever.
- Revocation is partial. `space rm` re-encrypts so the removed key cannot read new content. Ciphertext that key already pulled stays readable to it, and old commits keep the old ciphertext. If it matters, rotate the secrets the notes contained.
- No per-note access control. Every recipient reads every note in the space. Use two spaces for two audiences.
- Names are not secret from structure. File names are hashed, but the number of notes, their approximate sizes and when they change are visible in the remote.
- The manifest is not signed. Whoever can write to the remote can add their own public key to `sealed/<name>/space.toml`. A teammate who runs `space seal` after pulling that change would encrypt to the new key. Run `git incognito space list` and check the recipient count after a pull, and protect write access to the remote.
- No passphrase-protected ssh keys. Use an age key or an unencrypted ssh key.
- It does not protect the clear folder on your disk. Anyone with your account or an unlocked laptop reads it.

## Threat model in plain words

You trust: your own machine, the people whose public keys are in the manifest, and age (the encryption tool, see https://age-encryption.org).
You do not trust: the git host, the network, backups of the remote, and teammates you have not added.

## Layout

Inside the notes folder (`.incognito/`):

| Path | Synced | Holds |
| --- | --- | --- |
| `spaces/<name>/` | no | Clear notes you edit, plus `.space.toml` and a local seal cache. |
| `sealed/<name>/*.age` | yes | One age file per note. |
| `sealed/<name>/space.toml` | yes | Recipients (public keys only) and a random salt. |

The clear folder is excluded two ways: a line in the notes repo's `info/exclude` (local, cannot be overwritten by a pull) and a `/spaces/` line in the notes repo's `.gitignore` (committed, so a teammate's checkout gets it too).

Each note is stored as `sealed/<name>/<id>.age`. The id is the first 128 bits of SHA-256 over the space salt and the note path, so file names do not leak. The path is stored inside the encrypted payload and restored by `space open`.

## No history churn

age encryption is randomized, so encrypting the same note twice gives different bytes. To avoid a new commit for every seal, `space seal` keeps a local cache (in the clear folder, never synced) of each note's SHA-256 and the recipient set. A note whose content and recipients did not change keeps its existing ciphertext byte for byte. If you delete the cache or open the space on a new machine, the next seal re-encrypts everything once.

## Keys

Make an age key once:

```
$ git incognito space keygen
wrote ~/.config/git-incognito/age.key (keep it private, back it up)
recipient: age17kqva7mjr92jdx8phkvvt7hhpmrn773a7yap5vx02pgcwtrt3qwspfk9eu
```

- The file is created with mode 0600 and never overwritten. The default path is `$XDG_CONFIG_HOME/git-incognito/age.key`, or `~/.config/git-incognito/age.key`.
- Send teammates the `age1...` line (public). Never send the file.
- Lose the key and you lose the notes: back it up outside the repo.
- Instead of an age key you can use an ed25519 or RSA ssh key. Give the public key (`ssh-ed25519 AAAA...`) to `create` or `add`, and pass the private key file with `--identity`. The key comment is dropped.
- A space is encrypted to a fixed list of public keys. There is no shared password.

## Commands

```
git incognito space keygen [--out <file>]
git incognito space create <name> [--recipient <age1...|ssh pubkey>]... [--identity <file>]
git incognito space add <name> <recipient>
git incognito space rm <name> <recipient>
git incognito space seal <name>
git incognito space open <name> [--identity <file>]
git incognito space list [--json]
git incognito space doctor [--json]
```

All of them accept `--json`. Output shows paths and counts only, never note contents.

- `create` adds the public key of your default identity (if it exists) as the owner and always a recipient, plus every `--recipient`. With no key and no `--recipient` it fails.
- `add` and `rm` need the clear folder, so run `open` first on a machine that only has the sealed files. `add` only edits the manifest: run `seal` afterwards. `rm` re-seals right away. The owner and the last recipient cannot be removed.
- `seal` encrypts every regular file in the clear folder, drops ciphertext of deleted notes, and refreshes the sealed manifest. Symlinks and special files are skipped and counted.
- `open` decrypts into the clear folder with 0600 files. Files no identity can read are counted as skipped. It does not delete clear files that disappeared from the sealed set. It refuses paths that would leave the folder or go through a symlink.
- `doctor` exits 2 if a check fails.

## Example

```
$ git incognito space create team
created space team with 1 recipient(s)
write notes in .../.incognito/spaces/team, then: git incognito space seal team
$ git incognito space seal team
sealed 1, unchanged 0, removed 0, skipped 0 (symlinks or odd files)
$ git incognito space seal team
sealed 0, unchanged 1, removed 0, skipped 0 (symlinks or odd files)
$ git incognito sync
proj: committed=true pushed=true pulled=no-remote
$ git incognito space list
team  1 recipient(s)  1 sealed file(s)  open and sealed
$ git incognito space doctor
ok   clear folders ignored
ok   no clear file tracked
ok   no clear file in history
ok   space team sealed output synced
ok   space team up to date
```

A teammate pulls with `git incognito sync`, then runs `git incognito space open team` with their own key.

## Workflow

1. Owner: `space keygen`, `space create team --recipient <teammate key>`, write notes, `space seal team`, `sync`.
2. Teammate: `space keygen`, send the `age1...` line to the owner, wait to be added.
3. Owner: `space add team <their key>`, `space seal team`, `sync`.
4. Teammate: `sync`, `space open team`, edit, `space seal team`, `sync`.

Two people sealing at the same time can conflict on a `.age` file. The sealed files are binary, so resolve by taking one side and re-sealing from the merged clear folder.
