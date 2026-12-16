package cli

import (
	"io"
	"sort"

	"github.com/glincker/git-incognito/internal/git"
)

// Execute runs one command with an explicit state directory and no reliance on
// process environment for the home. It backs the public pkg/incognito package.
func Execute(home, cwd string, args []string, in io.Reader, out, errw io.Writer) int {
	c := &Ctx{Out: out, Err: errw, In: in, Home: home, Cwd: cwd, JSON: true}
	if len(args) == 0 {
		return c.usage()
	}
	fn, ok := commands[args[0]]
	if !ok {
		return c.usage()
	}
	if err := git.MinVersionOK(); err != nil {
		return c.fail(err)
	}
	if err := fn(c, args[1:]); err != nil {
		return c.fail(err)
	}
	return 0
}

// CommandNames lists the registered top level commands, sorted.
func CommandNames() []string {
	out := make([]string, 0, len(commands))
	for n := range commands {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
