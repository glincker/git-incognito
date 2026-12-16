// Package incognito is a small Go API over git-incognito: leak checks, secret
// scans, project status, context packs and the guard index.
//
// # Stability
//
// The exported API of this package follows the promise in docs/sdk.md. While
// the module is at v0.x the surface is frozen in practice: names are not
// removed or renamed, fields are only added, and breaking changes are listed
// in the changelog and announced one minor release ahead where possible. CI
// compares the API against the latest release tag. The sentinel errors, the
// [Error] type and the JSON-backed field names follow the CLI contract in
// docs/json-schema.md.
//
// # Model
//
// Open a [Project] from any path inside a git repository, then call its
// methods. Every method takes a context. It is checked before the work
// starts. The engine runs in process and cannot be stopped, so for read-only
// calls a cancelled context makes the call return ctx.Err() at once while the
// engine finishes in the background. [Project.Index] and [Project.Reindex]
// write state, so they always run to completion once started. Nothing here keeps
// package level state. The state directory defaults to $GITINCOGNITO_HOME or
// ~/.incognito and can be set per project with [WithHome].
//
// Leaks are data, not errors: [Project.Check] returns a report with OK false
// and the findings. Errors mean the check could not run. Match them with
// errors.Is against [ErrNotGitRepo], [ErrNotLinked], [ErrInvalidInput] and
// [ErrCommand], or read the engine message and exit code with errors.As to
// *[Error]. Context errors are returned as is.
//
// Findings never contain the text of a private note.
package incognito
