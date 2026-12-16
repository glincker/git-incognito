package pack

import (
	"errors"
	"regexp"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
)

var (
	rangeRe  = regexp.MustCompile(`^[A-Za-z0-9._/~^@{}+-]+(\.\.\.?[A-Za-z0-9._/~^@{}+-]+)?$`)
	symbolRe = regexp.MustCompile(`^\+\s*(?:export\s+)?(?:func\s+(?:\([^)]*\)\s*)?|class\s+|def\s+|fn\s+|type\s+|interface\s+|struct\s+|enum\s+|const\s+|function\s+)([A-Za-z_][A-Za-z0-9_]*)`)
)

// TaskFromDiff turns changed files and declared symbols into task text. With
// neither a range nor staged set it uses staged changes, else the working tree.
func (c Config) TaskFromDiff(repo, rng string, staged bool) (string, error) {
	var base []string
	switch {
	case rng != "":
		if strings.HasPrefix(rng, "-") || !rangeRe.MatchString(rng) {
			return "", errors.New("invalid range, use base..head")
		}
		base = []string{"diff", rng}
	case staged:
		base = []string{"diff", "--cached"}
	default:
		base = []string{"diff", "--cached"}
		if out, _ := git.Run(repo, "diff", "--cached", "--name-only"); out == "" {
			base = []string{"diff", "HEAD"}
		}
	}
	flags := []string{"--no-color", "--no-ext-diff", "--no-renames"}
	names, err := git.Run(repo, append(append(append([]string{}, base...), "--name-only"), flags...)...)
	if err != nil {
		return "", errors.New("could not read the diff")
	}
	diff, err := git.Run(repo, append(append(append([]string{}, base...), "-U0"), flags...)...)
	if err != nil {
		return "", errors.New("could not read the diff")
	}
	var b strings.Builder
	if br, err := git.Run(repo, "rev-parse", "--abbrev-ref", "HEAD"); err == nil && br != "HEAD" {
		b.WriteString("branch " + br + "\n")
	}
	b.WriteString("files " + strings.ReplaceAll(names, "\n", " ") + "\n")
	seen := map[string]bool{}
	for _, l := range strings.Split(diff, "\n") {
		if m := symbolRe.FindStringSubmatch(l); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			b.WriteString("symbol " + m[1] + "\n")
		}
	}
	out := b.String()
	if len(out) > c.MaxTaskBytes {
		out = strings.ToValidUTF8(out[:c.MaxTaskBytes], "")
	}
	return out, nil
}
