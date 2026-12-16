package attest

import (
	"fmt"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
)

// WriteNote stores the receipt as a git note on commit. It only touches the
// notes ref, never a branch or a tracked file.
func WriteNote(dir, commit string, e Envelope) error {
	b, err := e.Marshal()
	if err != nil {
		return err
	}
	args := append(git.Identity(dir), "notes", "--ref="+NotesRef, "add", "-f", "-m", string(b), commit)
	_, err = git.Run(dir, args...)
	return err
}

// ReadNote returns the receipt noted on commit, or ok=false when none exists.
func ReadNote(dir, commit string) (Envelope, bool, error) {
	out, err := git.Run(dir, "notes", "--ref="+NotesRef, "show", commit)
	if err != nil {
		if strings.Contains(out, "no note found") {
			return Envelope{}, false, nil
		}
		if !git.HasRef(dir, NotesRef) {
			return Envelope{}, false, nil
		}
		return Envelope{}, false, err
	}
	e, err := ParseEnvelope([]byte(out))
	return e, err == nil, err
}

// Publish pushes the notes ref and nothing else. The refspec has no plus and
// no force flag is used, so a diverged remote is an error, not an overwrite.
func Publish(dir, remote string) error {
	if remote == "" || strings.HasPrefix(remote, "-") {
		return fmt.Errorf("invalid remote %q", remote)
	}
	if !git.HasRef(dir, NotesRef) {
		return fmt.Errorf("no receipts yet: nothing in %s", NotesRef)
	}
	_, err := git.Run(dir, "push", "--no-verify", "--", remote, NotesRef+":"+NotesRef)
	return err
}
