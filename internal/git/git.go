package git

import (
	"fmt"
	"strings"
)

type Error struct {
	Args []string
	Out  string
	Err  error
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s: %v: %s", strings.Join(e.Args, " "), e.Err, e.Out)
}

func (e *Error) Unwrap() error { return e.Err }

func HasRef(dir, ref string) bool {
	_, err := Run(dir, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

// Identity returns -c flags so commits work on machines with no git identity.
func Identity(dir string) []string {
	if e, _ := Run(dir, "config", "user.email"); e != "" {
		return nil
	}
	return []string{"-c", "user.name=git-incognito", "-c", "user.email=git-incognito@localhost"}
}

func Commit(dir, msg string) error {
	args := append(Identity(dir), "commit", "-q", "-m", msg)
	_, err := Run(dir, args...)
	return err
}
