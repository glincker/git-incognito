package project

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/git"
)

// Worktree is one entry of `git worktree list`. The first entry is the
// primary checkout.
type Worktree struct {
	Path   string
	Branch string
	Bare   bool
}

func Worktrees(dir string) ([]Worktree, error) {
	out, err := git.Run(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var wts []Worktree
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			wts = append(wts, Worktree{Path: filepath.FromSlash(strings.TrimPrefix(line, "worktree "))})
		case len(wts) == 0:
		case line == "bare":
			wts[len(wts)-1].Bare = true
		case strings.HasPrefix(line, "branch "):
			wts[len(wts)-1].Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		}
	}
	return wts, nil
}

// LinkState describes the layer entry inside a linked worktree.
const (
	LayerOK       = "linked"
	LayerMissing  = "missing"
	LayerConflict = "conflict"
)

// LayerState checks dir/.incognito against the notes folder it must point to.
func LayerState(dir, notes string) string {
	link := filepath.Join(dir, ".incognito")
	fi, err := os.Lstat(link)
	if err != nil {
		return LayerMissing
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		return LayerConflict
	}
	got, e1 := filepath.EvalSymlinks(link)
	want, e2 := filepath.EvalSymlinks(notes)
	if e1 != nil || e2 != nil || got != want {
		return LayerConflict
	}
	return LayerOK
}

// LinkLayer points dir/.incognito at notes. It only creates a missing entry
// and never replaces a real folder or a symlink that goes somewhere else.
func LinkLayer(dir, notes string) (string, error) {
	if real, err := filepath.EvalSymlinks(dir); err != nil || real != dir {
		if err != nil {
			return "", err
		}
		dir = real
	}
	switch LayerState(dir, notes) {
	case LayerOK:
		return LayerOK, nil
	case LayerConflict:
		return LayerConflict, nil
	}
	if err := os.Symlink(notes, filepath.Join(dir, ".incognito")); err != nil {
		return "", err
	}
	return "created", nil
}

// UnlinkLayer removes only a symlink to notes, so a real folder is untouched.
func UnlinkLayer(dir, notes string) bool {
	link := filepath.Join(dir, ".incognito")
	if t, err := os.Readlink(link); err != nil || (t != notes && LayerState(dir, notes) != LayerOK) {
		return false
	}
	return os.Remove(link) == nil
}

const (
	checkoutStart = "# git-incognito-worktree:start"
	checkoutEnd   = "# git-incognito-worktree:end"
	nullSHA       = "0000000000000000000000000000000000000000"
)

func checkoutBlock(bin, home string) string {
	env := ""
	if home != "" {
		env = "GITINCOGNITO_HOME=" + shQuote(home) + " "
	}
	return checkoutStart + `
if [ "$1" = ` + nullSHA + ` ] && [ -x ` + shQuote(bin) + ` ]; then
  ` + env + shQuote(bin) + ` worktree link --quiet >/dev/null 2>&1 || true
fi
` + checkoutEnd + "\n"
}

func stripCheckout(s string) string {
	i := strings.Index(s, checkoutStart)
	j := strings.Index(s, checkoutEnd)
	if i < 0 || j < i {
		return s
	}
	return s[:i] + strings.TrimPrefix(s[j+len(checkoutEnd):], "\n")
}

func checkoutPath(root string) (string, error) {
	dir, err := gitPath(root, "hooks")
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "post-checkout"), nil
}

// InstallCheckout writes or refreshes our block in post-checkout and leaves
// every other line of the hook as it was.
func InstallCheckout(root, bin string) error {
	env, err := InspectHooks(root)
	if err != nil {
		return err
	}
	if env.Exposed {
		return refusal(env)
	}
	p := filepath.Join(env.Dir, "post-checkout")
	if err := os.MkdirAll(env.Dir, 0o755); err != nil {
		return err
	}
	old, _ := os.ReadFile(p)
	block := checkoutBlock(bin, envvar.Get("GITINCOGNITO_HOME"))
	orig := p + ".gi-orig"
	if isWrapper(string(old)) {
		return writeHook(p, "#!/bin/sh\n"+chainMark+" post-checkout.gi-orig\n"+block+"exec \"$(dirname \"$0\")/post-checkout.gi-orig\" \"$@\"\n")
	}
	if len(old) > 0 && !strings.Contains(string(old), checkoutStart) && !shellHook(string(old)) {
		if err := os.Rename(p, orig); err != nil {
			return err
		}
		return writeHook(p, "#!/bin/sh\n"+chainMark+" post-checkout.gi-orig\n"+block+"exec \"$(dirname \"$0\")/post-checkout.gi-orig\" \"$@\"\n")
	}
	rest := stripCheckout(string(old))
	var out string
	if first, tail, ok := strings.Cut(rest, "\n"); ok && strings.HasPrefix(first, "#!") {
		out = first + "\n" + block + tail
	} else if strings.HasPrefix(rest, "#!") {
		out = rest + "\n" + block
	} else {
		out = "#!/bin/sh\n" + block + rest
	}
	if out == string(old) {
		return nil
	}
	return writeHook(p, out)
}

// RemoveCheckout drops our block, and the file too when nothing else is left.
func RemoveCheckout(root string) error {
	p, err := checkoutPath(root)
	if err != nil {
		return err
	}
	old, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	if isWrapper(string(old)) {
		orig := p + ".gi-orig"
		if _, err := os.Stat(orig); err == nil {
			return os.Rename(orig, p)
		}
		return os.Remove(p)
	}
	rest := stripCheckout(string(old))
	if rest == string(old) {
		return nil
	}
	if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), "#!/bin/sh")) == "" {
		return os.Remove(p)
	}
	return os.WriteFile(p, []byte(rest), 0o755)
}

func CheckoutInstalled(root string) bool {
	p, err := checkoutPath(root)
	if err != nil {
		return false
	}
	b, _ := os.ReadFile(p)
	return strings.Contains(string(b), checkoutStart)
}
