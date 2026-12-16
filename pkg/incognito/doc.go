// Package incognito is a small Go API over git-incognito: leak checks, secret
// scans, project status, context packs and the guard index.
//
// # Stability
//
// This package is experimental. While the module is at v0.x, names, fields
// and behavior may change in any minor release. Patch releases only fix bugs.
// The sentinel errors and the JSON-backed field names follow the CLI
// contract in docs/json-schema.md, so those change least.
//
// # Model
//
// Open a [Project] from any path inside a git repository, then call its
// methods. Every method takes a context. The context is checked before the
// work starts; a call already running is not interrupted. Nothing here keeps
// package level state. The state directory defaults to $GITINCOGNITO_HOME or
// ~/.incognito and can be set per project with [WithHome].
//
// Leaks are data, not errors: [Project.Check] returns a report with OK false
// and the findings. Errors mean the check could not run. Match them with
// errors.Is against [ErrNotGitRepo], [ErrNotLinked], [ErrInvalidInput] and
// [ErrCommand].
//
// Findings never contain the text of a private note.
package incognito
