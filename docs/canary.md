# Canary strings

A canary is a unique, harmless-looking marker line planted in a private note.
If that exact line later shows up in a diff, a commit, a pasted text or a public
page, you know the note's text was copied out. Tokens are 96 random bits written
as 24 hex characters inside an HTML comment (`<!-- build: <token> -->`), so
they look like a build id and not like a secret to scanners.

## Commands

    git incognito canary plant [--file <note>]
    git incognito canary list [--json]
    git incognito canary check [--stdin | --range base..head | --staged | <path...>] [--json]
    git incognito canary watch --url <https url> [--url ...] [--once] [--json]
    git incognito canary remove <token>

- `plant` marks one note, or every markdown note in `.incognito/` when `--file`
  is left out. It is idempotent: a note that already has a registered marker
  keeps it. It refuses paths outside the notes folder (symlinks are resolved
  first) and files that the project repo tracks.
- `check` exits 0 when clean, 2 when a token is found, 1 on error, like the
  guard. Output names the token and where it was planted, never the
  surrounding text. JSON carries `"schema": 1`.
- `watch` fetches each given public URL with a plain HTTPS GET (no
  credentials, at most 3 redirects, https only) and reports any token in the
  body.
- `remove` forgets a token. The marker line stays in the note.

The registry lives at `<state dir>/canary/registry.json` with mode 0600
(token, note path, project, planted time). It is never written inside a
tracked project file.

Other code can call `cli.CanaryFind(home, source, text)` to look for planted
tokens in any text.

## Limits

- A canary proves exposure only if the marker is copied verbatim. A paraphrase,
  a translation or a screenshot carries no token.
- It does not prevent a leak. It tells you after the fact, or blocks a known
  token when something calls the check before sending.
- Markers copied into agent adapter output show up too. That is useful for
  spotting leakage through agent context, but expect it.
- `watch` only fetches the URLs you give it. Finding unknown places (code
  search, issue search) is out of scope for now.

## Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `GITINCOGNITO_HOME` | `~/.incognito` | state directory holding the registry |
| `GITINCOGNITO_CANARY_TIMEOUT_SECS` | 10 | per-URL timeout for `watch` |
| `GITINCOGNITO_CANARY_MAX_BYTES` | 2097152 | body size cap for `watch` and file checks |
