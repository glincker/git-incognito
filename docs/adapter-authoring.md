# Write your own adapter

Drop one TOML file in `~/.incognito/adapters/` and your tool sees your private notes. This takes about five minutes.

```sh
git incognito adapters validate ~/.incognito/adapters/mytool.toml
git incognito adapters schema > adapter.schema.json
```

## The file in one look

Four top-level keys are required: `id`, `name`, `status`, and at least one `[[target]]`. `doc` and `note` are optional.

| Key | Meaning |
| --- | --- |
| `id` | Lowercase letters, digits and dashes. A user adapter with a built-in id replaces the built-in. |
| `name` | Name shown in `adapters list`. |
| `status` | `stable` runs by default. `experimental` needs `--tool <id>`. |

Each `[[target]]` maps one notes folder to one place the tool reads:

| Key | Values | Default |
| --- | --- | --- |
| `source` | `prompts`, `skills`, `rules`, `agents`, `devcontainer` | required unless `mode = "block"` |
| `entry` | `file`, `dir` | `file` |
| `mode` | `symlink`, `file`, `block` | `symlink` |
| `layout` | `each`, `merged`, `single` | `each` |
| `path` | Relative path. `layout = "each"` needs `{name}` or `{file}` in it. | required |
| `frontmatter` | Text before each generated file. File mode with layout `each` only. | none |
| `header` | Text at the top of a merged file. | none |
| `body` | Text of a managed block. Required for `mode = "block"`. | none |
| `max_bytes` | Size limit. Layout `merged` only. | none |

`{file}` is the file name with its extension. `{name}` is the name without it.

Valid combinations:

- `symlink` needs layout `each`.
- `file` takes layout `each` or `merged`, and entries must be files.
- `block` needs layout `single` and a `body`.

## Example 1: a linked file

Your tool reads `.mytool/prompts/*.md`. Link each private prompt there.

```toml
#:schema ./adapter.schema.json
id = "mytool"
name = "My Tool"
status = "experimental"
doc = "https://example.com/mytool/docs"

[[target]]
source = "prompts"
path = ".mytool/prompts/{file}"
```

`mode` is `symlink` by default, so each note in `.incognito/prompts/` becomes a symlink. Edit the note and the tool sees the change.

## Example 2: a merged file

Your tool reads one file, `.mytool/rules.md`. Join all private rules into it.

```toml
#:schema ./adapter.schema.json
id = "mytool"
name = "My Tool"
status = "experimental"
note = "Edit the notes, not the generated file."

[[target]]
source = "rules"
mode = "file"
layout = "merged"
path = ".mytool/rules.md"
header = "Private rules assembled by git-incognito. Edit the notes, not this file.\n"
max_bytes = 20000
```

`max_bytes` makes apply stop with exit code 2 when the merged result is too large. Run `git incognito adapters apply --tool mytool` again after you edit notes.

## Check it

```sh
git incognito adapters validate mytool.toml
git incognito adapters validate mytool.toml --json
```

A good file prints `ok` and exits 0. A bad file prints `file:line: message` and exits 1. Validate uses the same parser as `adapters list` and `apply`, so a file that passes here loads there.

## Editor help with the schema

`git incognito adapters schema` prints a JSON Schema (draft 2020-12). It lists every key, the allowed values and the cross-field rules above. The key names and enums come from the same tables the validator uses, and a test fails if they drift apart.

Taplo (and the Even Better TOML extension for VS Code) reads a schema from a `#:schema` comment at the top of the file. The path can be relative to the TOML file or a URL. This is from the Taplo directives docs.

```sh
git incognito adapters schema > ~/.incognito/adapters/adapter.schema.json
```

Then start your adapter with `#:schema ./adapter.schema.json`. The comment is ignored by git-incognito.

Not verified: how far Taplo evaluates the `if`/`then`/`else` rules. Completion and unknown-key errors should work. Treat `adapters validate` as the final word.

## Limits

The parser reads a small TOML subset: top-level keys, `[[target]]` tables, quoted strings, integers and one-line string arrays. Other tables and multi-line strings are rejected with a line number. See [adapters.md](adapters.md) for the built-in adapters and how apply and remove work.
