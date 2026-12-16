# Go and Node API

Use git-incognito from your own code. Both APIs are experimental while the project is at v0.x: names and fields can change in a minor release. Patch releases only fix bugs. The JSON field names they return follow [json-schema.md](json-schema.md), which a test pins.

Both wrap the same engine as the CLI, so a project must be linked (`git incognito link`) for note-aware checks and `pack`. `Scan` and `CheckStaged` work on any git repository.

## Go

```sh
go get github.com/glincker/git-incognito@latest
```

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/glincker/git-incognito/pkg/incognito"
)

func main() {
	ctx := context.Background()
	p, err := incognito.Open(".")
	if err != nil {
		log.Fatal(err)
	}

	rep, err := p.CheckText(ctx, "Release notes for the orchid cutover", incognito.KindPRBody)
	switch {
	case errors.Is(err, incognito.ErrNotLinked):
		log.Fatal("run: git incognito link")
	case err != nil:
		log.Fatal(err)
	}
	fmt.Println("check ok:", rep.OK, "findings:", len(rep.Findings))

	scan, err := p.Scan(ctx, incognito.ScanOptions{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("scan ok:", scan.OK, "files:", scan.FilesScanned)

	pk, err := p.Pack(ctx, "orchid cutover", 2000)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("pack items:", len(pk.Items), "tokens:", pk.UsedTokens, "of", pk.Budget)
}
```

Run in a linked project with one note:

```text
check ok: true findings: 0
scan ok: true files: 3
pack items: 1 tokens: 202 of 2000
```

| Call | Does |
| --- | --- |
| `Open(path, WithHome(dir))` | A project for the repo that contains `path`. |
| `CheckText(ctx, text, kind)` | Leak check for a commit message, PR body or command. |
| `CheckStaged(ctx)`, `CheckRange(ctx, base, head)` | Leak check of staged changes or a commit range. |
| `Scan(ctx, ScanOptions{Paths, Staged, History})` | Secret scan of agent files and extra paths. |
| `Status(ctx)` | Linked, dirty, ahead, behind, last sync. |
| `Pack(ctx, task, budget)` | Notes for a task within a token budget. |
| `Index(ctx)`, `Reindex(ctx)` | Rebuild the guard index, or rebuild it with a new key. |

Notes on behavior:

- A leak is data: `rep.OK` is false and `rep.Findings` lists it. Errors mean the check could not run. Match them with `errors.Is` against `ErrNotGitRepo`, `ErrNotLinked`, `ErrInvalidInput` and `ErrCommand`.
- The context is checked before a call starts. A call already running is not interrupted.
- There is no package level state. The state directory is `$GITINCOGNITO_HOME` (default `~/.incognito`) unless you pass `WithHome`. Engine settings such as guard thresholds still come from `GITINCOGNITO_*` environment variables, which are process wide.
- The package runs the engine in process, so your binary links the whole CLI code. It does not need the `git-incognito` binary, but it does need `git` 2.42 or newer.

## Node

```sh
npm i git-incognito
```

```js
const { check, scan } = require("git-incognito");

const report = check({ text: "Release notes for the orchid cutover", kind: "pr-body" });
console.log("check ok:", report.ok, "findings:", report.findings.length);

const secrets = scan([]);
console.log("scan ok:", secrets.ok, "files:", secrets.files_scanned);
```

Output in the same project:

```text
check ok: true findings: 0
scan ok: true files: 3
```

| Call | Does |
| --- | --- |
| `binaryPath()` | Path of the binary that will run. |
| `run(args, { cwd, env, input, timeout })` | Run once. Returns `{ code, stdout, stderr }`, never throws for a non-zero exit. |
| `check({ staged, range, text, kind, cwd })` | Leak guard. With no option it checks the staged changes. |
| `scan(paths, { cwd, staged, history })` | Secret scan. |

`check` and `scan` run the binary with `--json`. Exit code 2 (a finding) returns the report with `ok: false`. Any other failure throws an `Error` with the engine message and a `code` field. Set `GITINCOGNITO_BIN` to use a specific binary (a local build, or an unsupported platform). The Node wrapper has no dependencies and no install script. Type definitions are in `index.d.ts`.

The Node `check` takes options, not a list of paths, because the guard reads the staged diff, a range or text. There is no command that checks arbitrary paths for leaks.
