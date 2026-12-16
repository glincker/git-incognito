package space

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
)

// Info is one row of `space list`.
type Info struct {
	Name       string `json:"name"`
	Owner      string `json:"owner,omitempty"`
	Recipients int    `json:"recipients"`
	Open       bool   `json:"open"`
	Sealed     bool   `json:"sealed"`
	Files      int    `json:"files"`
}

// List returns every space seen in the clear or sealed location.
func List(notes string) ([]Info, error) {
	names := map[string]bool{}
	for _, root := range []string{clearRoot, sealedRoot} {
		ents, err := os.ReadDir(filepath.Join(notes, root))
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() {
				names[e.Name()] = true
			}
		}
	}
	var out []Info
	for n := range names {
		s, err := New(notes, n)
		if err != nil {
			continue
		}
		in := Info{Name: n}
		if m, err := s.LoadClear(); err == nil {
			in.Open = true
			in.Owner, in.Recipients = m.Owner, len(m.Recipients)
		}
		if m, err := s.LoadSealed(); err == nil {
			in.Sealed = true
			if !in.Open {
				in.Owner, in.Recipients = m.Owner, len(m.Recipients)
			}
		}
		if ents, err := os.ReadDir(s.SealedDir()); err == nil {
			for _, e := range ents {
				if strings.HasSuffix(e.Name(), ".age") {
					in.Files++
				}
			}
		}
		out = append(out, in)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Check is one doctor finding.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// Doctor verifies that clear text cannot reach the synced history and that
// the sealed output is what gets committed. Paths and counts only.
func Doctor(notes string) []Check {
	var cs []Check
	add := func(name string, ok bool, detail string) { cs = append(cs, Check{name, ok, detail}) }

	_, err := git.Run(notes, "rev-parse", "--git-dir")
	if err != nil {
		add("notes repo", false, "not a git checkout")
		return cs
	}
	_, ierr := git.Run(notes, "check-ignore", "-q", "--no-index", clearRoot+"/x/probe.md")
	add("clear folders ignored", ierr == nil, "spaces/ must be in info/exclude or .gitignore")

	tracked, _ := git.Run(notes, "ls-files", "--", clearRoot)
	add("no clear file tracked", tracked == "", countLines(tracked, "tracked file(s) under spaces/"))

	hist, _ := git.Run(notes, "log", "--all", "--format=%h", "--", clearRoot)
	add("no clear file in history", hist == "", countLines(hist, "commit(s) touched spaces/"))

	infos, _ := List(notes)
	for _, in := range infos {
		s, _ := New(notes, in.Name)
		if !in.Sealed {
			add("space "+in.Name+" sealed", false, "nothing sealed yet: run git incognito space seal "+in.Name)
			continue
		}
		untracked, _ := git.Run(notes, "status", "--porcelain", "--", filepath.ToSlash(filepath.Join(sealedRoot, in.Name)))
		add("space "+in.Name+" sealed output synced", untracked == "", countLines(untracked, "sealed change(s) not committed yet: run git incognito sync"))
		if in.Open {
			add("space "+in.Name+" up to date", s.pending() == 0, strconv.Itoa(s.pending())+" file(s) changed since the last seal")
		}
	}
	return cs
}

func countLines(s, what string) string {
	if s == "" {
		return ""
	}
	return strconv.Itoa(len(strings.Split(s, "\n"))) + " " + what
}

// pending counts clear files that differ from the last seal.
func (s Space) pending() int {
	files, _, err := s.clearFiles()
	if err != nil {
		return 0
	}
	st := s.loadState()
	n := 0
	for _, rel := range files {
		body, err := os.ReadFile(filepath.Join(s.ClearDir(), filepath.FromSlash(rel)))
		if err != nil || st.Files[rel].Sum != sumHex(body) {
			n++
		}
	}
	for rel := range st.Files {
		if _, err := os.Lstat(filepath.Join(s.ClearDir(), filepath.FromSlash(rel))); err != nil {
			n++
		}
	}
	return n
}
