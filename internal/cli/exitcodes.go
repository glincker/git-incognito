package cli

// Exit codes. Scripts and hooks branch on these, so the values never change.
// The table is also in docs/json-schema.md.
const (
	// ExitOK means the command did what was asked and found nothing wrong.
	ExitOK = 0
	// ExitError means the command failed: bad usage, a missing store or
	// project, a git or I/O error. Also used when a report found problems
	// that are not a leak (audit, policy lint errors).
	ExitError = 1
	// ExitUnsafe means the tool stopped on purpose and needs a human: a leak
	// or a secret was found, a conflict is open, or the state is one the
	// tool will not touch (symlinks, unsynced notes, a tracked pointer).
	ExitUnsafe = 2
)
