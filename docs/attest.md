# Leak receipts

A receipt is a signed statement that the guard ran over an exact commit range and found no private content. CI or a teammate can check it without seeing your notes.

It proves a check ran. It does not prove nothing leaked.

## Quick start

```sh
git incognito attest create --range origin/main..HEAD --key ~/.ssh/id_ed25519
git incognito attest publish --remote origin
git incognito attest verify --allowed-signers .github/allowed_signers
```

## Commands

| Command | What it does |
| --- | --- |
| `attest create [--range base..head] [--key path] [--json]` | Runs the guard over the range. If it is clean, signs a receipt. A leak exits 2 and writes nothing. |
| `attest publish --remote <name>` | Pushes `refs/notes/git-incognito-receipts` and no other ref. Never forces. Refuses the private notes remote. |
| `attest verify [--range ...] [--allowed-signers file] [--receipt file] [--json]` | Checks signature, range and tool version. Reads the git note unless `--receipt` is given. |

Without `--range`, create covers commits not pushed yet. The signing key is `--key`, then `GITINCOGNITO_ATTEST_KEY`, then your git SSH signing key (`gpg.format=ssh`, `user.signingkey`).

Verify exits 0 for `ok`, 2 for `stale`, `invalid` or `unsigned`, and 1 for an error such as a missing signers file.

## What is signed

A DSSE envelope (`application/vnd.git-incognito.receipt+json`), signed with `ssh-keygen -Y sign` in the namespace `git-incognito-receipt`. The payload holds:

- schema version, range, head commit id, head tree id
- the ids of every commit scanned, and the commits just outside the range
- tool version, fingerprint index version and state
- digests of the guard parameters and of the policy, if one exists
- counts of files and chunks checked, and a timestamp

It holds no note text, no note paths, no file paths and no fingerprint values. The block word list is not in the digests.

Receipts are stored as a git note on the head commit, and as a file under the state directory (`attest/<project>/`). Notes stay local until you run `attest publish`. Fetch them with `git fetch origin refs/notes/git-incognito-receipts:refs/notes/git-incognito-receipts`.

## Verifying in CI

Commit an allowed signers file with one line per trusted key:

```
alice namespaces="git-incognito-receipt" ssh-ed25519 AAAA...
```

A CI job fetches the notes ref, then runs `git incognito attest verify --allowed-signers <file>`. A failing exit code fails the job. This repo ships no workflow for it.

A pass means: a trusted key signed a receipt, and the commits in the range are exactly the ones the guard scanned. A `stale` result means commits were added after the receipt.

## Limits

- It attests that a process ran. A leak the guard cannot detect is not covered.
- Trust comes from the signer key. Anyone holding an allowed key can sign a receipt without running the guard.
- A leak found later, or a rule added later, does not change an old receipt.
- Create needs a fingerprint index, so link the project first.
- Signing and verifying need `ssh-keygen` from a recent OpenSSH (8.0 or newer).

## Settings

| Variable | Default | Effect |
| --- | --- | --- |
| `GITINCOGNITO_ATTEST_KEY` | none | Signing key path for create. |
| `GITINCOGNITO_ATTEST_ALLOWED_SIGNERS` | none | Allowed signers file for verify. |
| `GITINCOGNITO_ATTEST_MAX_AGE_DAYS` | 0 (off) | Receipts older than this verify as stale. |
| `GITINCOGNITO_ATTEST_MIN_INDEX_VERSION` | 1 | Receipts from an older index version are invalid. |
| `GITINCOGNITO_ATTEST_NOTE_SEARCH_DEPTH` | 50 | How many commits back verify looks for a note. |
