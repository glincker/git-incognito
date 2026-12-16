package git

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
)

// MinMajor and MinMinor are the oldest supported git, the first release with
// `worktree add --orphan`.
const (
	MinMajor = 2
	MinMinor = 42
)

// Version is a parsed git version. Distro suffixes are ignored.
type Version struct{ Major, Minor, Patch int }

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

// AtLeast reports whether v is at or above major.minor.
func (v Version) AtLeast(major, minor int) bool {
	return v.Major > major || (v.Major == major && v.Minor >= minor)
}

var verRe = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

// ParseVersion reads the output of `git --version`.
func ParseVersion(s string) (Version, error) {
	m := verRe.FindStringSubmatch(s)
	if m == nil {
		return Version{}, fmt.Errorf("cannot parse git version %q", s)
	}
	v := Version{}
	v.Major, _ = strconv.Atoi(m[1])
	v.Minor, _ = strconv.Atoi(m[2])
	if m[3] != "" {
		v.Patch, _ = strconv.Atoi(m[3])
	}
	return v, nil
}

// Probe runs `git --version`.
func Probe(ctx context.Context) (Version, error) {
	out, err := RunContext(ctx, "", "--version")
	if err != nil {
		return Version{}, fmt.Errorf("git not found: %w", err)
	}
	return ParseVersion(out)
}

// MinVersionOK enforces the supported minimum with a clear error.
func MinVersionOK() error {
	v, err := Probe(context.Background())
	if err != nil {
		return err
	}
	if !v.AtLeast(MinMajor, MinMinor) {
		return fmt.Errorf("git %d.%d or newer required, found %s", MinMajor, MinMinor, v)
	}
	return nil
}

// Capability names a git feature gated by version.
type Capability string

const (
	CapOrphanWorktree Capability = "worktree-orphan" // worktree add --orphan
	CapLsFilesFormat  Capability = "ls-files-format" // ls-files --format
	CapEndOfOptions   Capability = "end-of-options"  // --end-of-options
)

var capMin = map[Capability][2]int{
	CapOrphanWorktree: {2, 42},
	CapLsFilesFormat:  {2, 38},
	CapEndOfOptions:   {2, 24},
}

// Has reports whether v supports c. Unknown capabilities report false.
func (v Version) Has(c Capability) bool {
	m, ok := capMin[c]
	return ok && v.AtLeast(m[0], m[1])
}
