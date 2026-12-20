package project

import (
	"fmt"
	"github.com/glincker/git-incognito/internal/fsx"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
)

type Info struct {
	Root  string
	IsGit bool
	Name  string
	// Main is the primary worktree of the repo and Linked is true when Root is
	// another worktree. Rel is the folder inside Root ("" at the top).
	Main   string
	Rel    string
	Linked bool
}

// Detect treats a plain folder as a project too (no exclude or guard needed).
func Detect(cwd string) Info {
	out, err := git.Run(cwd, "rev-parse", "--show-toplevel", "--show-prefix")
	if err != nil {
		return Info{Root: cwd, Name: filepath.Base(cwd)}
	}
	root, rel, _ := strings.Cut(out, "\n")
	// git prints forward slashes on Windows, registry paths use the native form.
	root = filepath.FromSlash(root)
	info := Info{Root: root, IsGit: true, Name: filepath.Base(root), Main: root,
		Rel: strings.TrimSuffix(strings.TrimSpace(rel), "/")}
	if wts, err := Worktrees(root); err == nil && len(wts) > 0 && !wts[0].Bare {
		info.Main = wts[0].Path
		info.Linked = info.Main != root
		// A linked worktree is named after the repo, not its own folder.
		if info.Linked {
			info.Name = filepath.Base(info.Main)
		}
	}
	return info
}

// Candidates lists the registry paths that can own cwd, deepest first: a
// package folder with its own layer wins over the repo root.
func (i Info) Candidates() []string {
	base := i.Main
	if base == "" {
		base = i.Root
	}
	var out []string
	rel := i.Rel
	for rel != "" {
		out = append(out, filepath.Join(base, filepath.FromSlash(rel)))
		rel = strings.TrimSuffix(strings.TrimSuffix(rel, filepath.Base(rel)), "/")
	}
	return append(out, base)
}

// Local maps a registry path under the primary worktree to the same place in
// the worktree the user is standing in.
func (i Info) Local(p string) string {
	if !i.Linked {
		return p
	}
	if rel, err := filepath.Rel(i.Main, p); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.Join(i.Root, rel)
	}
	return p
}

// ExcludeLines are the info/exclude entries for the layer at rel ("" = root).
// The folder entry has no trailing slash form for worktrees, see LinkExclude.
func ExcludeLines(rel string) []string {
	if rel == "" {
		return []string{".incognito/", "CLAUDE.local.md"}
	}
	return []string{rel + "/.incognito/", rel + "/CLAUDE.local.md"}
}

// LocalFileExcludes are anchored info/exclude lines for per-machine agent
// files at layer rel ("" = root). Excluding is harmless for a tracked file.
func LocalFileExcludes(rel string) []string {
	out := []string{"/.claude/settings.local.json"}
	if rel != "" {
		out = []string{"/" + rel + "/.claude/settings.local.json"}
	}
	return out
}

func gitPath(root, rel string) (string, error) {
	out, err := git.Run(root, "rev-parse", "--git-path", rel)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join(root, out)
	}
	return out, nil
}

func AddExclude(root string, lines ...string) error {
	p, err := gitPath(root, "info/exclude")
	if err != nil {
		return err
	}
	b, _ := os.ReadFile(p)
	have := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		have[strings.TrimSpace(l)] = true
	}
	var add []string
	for _, l := range lines {
		if !have[l] {
			add = append(add, l)
		}
	}
	if len(add) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	prefix := ""
	if len(b) > 0 && !strings.HasSuffix(string(b), "\n") {
		prefix = "\n"
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(prefix + strings.Join(add, "\n") + "\n")
	return err
}

func Excluded(root, line string) bool {
	p, err := gitPath(root, "info/exclude")
	if err != nil {
		return false
	}
	b, _ := os.ReadFile(p)
	for _, l := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(l) == line {
			return true
		}
	}
	return false
}

func RemoveExclude(root string, lines ...string) error {
	p, err := gitPath(root, "info/exclude")
	if err != nil {
		return err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	drop := map[string]bool{}
	for _, l := range lines {
		drop[l] = true
	}
	var keep []string
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		if !drop[strings.TrimSpace(l)] {
			keep = append(keep, l)
		}
	}
	return fsx.WriteFileAtomic(p, []byte(strings.Join(keep, "\n")+"\n"), 0o644)
}

const (
	markStart   = "<!-- gitincognitor:start -->"
	markEnd     = "<!-- gitincognitor:end -->"
	pointerBody = "Private notes live in `.incognito/` (not tracked by this repo).\n" +
		"Read them for context and write new notes there, then run `git incognito sync`.\n" +
		"Other commands: `git incognito status`, `git incognito doctor` (all accept --json).\n"
)

// importAgents keeps Claude Code loading a tracked AGENTS.md: CLAUDE.local.md
// would otherwise be the only file it reads for this folder.
const importAgents = "@AGENTS.md\n"

func pointerBlock(agents bool) string {
	extra := ""
	if agents {
		extra = importAgents
	}
	return markStart + "\n" + pointerBody + extra + markEnd + "\n"
}

func tracksAgents(dir string) bool {
	if _, err := git.Run(dir, "ls-files", "--error-unmatch", "--", "AGENTS.md"); err == nil {
		return true
	}
	return false
}

func splitPointer(s string) (before, after string, found bool) {
	i := strings.Index(s, markStart)
	j := strings.Index(s, markEnd)
	if i < 0 || j < i {
		return s, "", false
	}
	return s[:i], s[j+len(markEnd):], true
}

func WritePointer(root string) error {
	f := filepath.Join(root, "CLAUDE.local.md")
	b, _ := os.ReadFile(f)
	before, after, found := splitPointer(string(b))
	agents := tracksAgents(root)
	var out string
	if found {
		out = before + pointerBlock(agents) + strings.TrimPrefix(after, "\n")
	} else {
		out = string(b)
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		out += pointerBlock(agents)
	}
	return fsx.WriteFileAtomic(f, []byte(out), 0o644)
}

func RemovePointer(root string) error {
	f := filepath.Join(root, "CLAUDE.local.md")
	b, err := os.ReadFile(f)
	if err != nil {
		return nil
	}
	before, after, found := splitPointer(string(b))
	if !found {
		return nil
	}
	rest := before + strings.TrimPrefix(after, "\n")
	if strings.TrimSpace(rest) == "" {
		return os.Remove(f)
	}
	return fsx.WriteFileAtomic(f, []byte(rest), 0o644)
}

var (
	schemeRe = regexp.MustCompile(`^[a-z+]+://`)
	userRe   = regexp.MustCompile(`^[^@/]+@`)
)

func normalize(u string) string {
	u = strings.ToLower(strings.TrimSpace(u))
	// Windows paths: C:\x\r.git and C:/x/r.git name the same remote.
	u = strings.ReplaceAll(u, `\`, "/")
	u = strings.TrimSuffix(strings.TrimSuffix(u, "/"), ".git")
	u = schemeRe.ReplaceAllString(u, "")
	u = userRe.ReplaceAllString(u, "")
	return strings.Replace(u, ":", "/", 1)
}

// SharesRemote reports whether any remote of the project equals notesRemote.
func SharesRemote(root, notesRemote string) bool {
	out, err := git.Run(root, "remote", "-v")
	if err != nil {
		return false
	}
	want := normalize(notesRemote)
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && normalize(f[1]) == want {
			return true
		}
	}
	return false
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ValidName guards every place a project name becomes a path or branch.
func ValidName(name string) error {
	if !nameRe.MatchString(name) || strings.Contains(name, "..") {
		return fmt.Errorf("invalid project name %q: use letters, digits, dot, dash or underscore, starting with a letter or digit (pass --name)", name)
	}
	return nil
}

// PointerTracked reports whether the project repo tracks CLAUDE.local.md,
// in which case writing the pointer would modify a tracked file.
func PointerTracked(root string) bool {
	_, err := git.Run(root, "ls-files", "--error-unmatch", "--", "CLAUDE.local.md")
	return err == nil
}
