package guard

import (
	"strings"

	"github.com/glincker/git-incognito/internal/git"
)

// ContactSchema is the version of the JSON report of `scan`.
const ContactSchema = 1

// ContactFinding is an agent finding plus where it lives in git.
type ContactFinding struct {
	AgentFinding
	Source  string `json:"source"`
	Tracked bool   `json:"tracked"`
	Pushed  bool   `json:"pushed"`
}

type ContactReport struct {
	Schema       int              `json:"schema"`
	OK           bool             `json:"ok"`
	Root         string           `json:"root"`
	InGit        bool             `json:"in_git"`
	Mode         string           `json:"mode"`
	Findings     []ContactFinding `json:"findings"`
	FilesScanned int              `json:"files_scanned"`
	Revisions    int              `json:"revisions_scanned,omitempty"`
	Truncated    bool             `json:"truncated,omitempty"`
	NextSteps    []string         `json:"next_steps"`
}

// FirstContact scans a repo that needs no setup: agent files on disk plus
// history when the folder is a git repo. It never writes anything.
func FirstContact(root string, st ScanSettings) (ContactReport, error) {
	inGit := false
	if _, err := git.Run(root, "rev-parse", "--git-dir"); err == nil {
		inGit = true
	}
	rep, err := ScanAgentFiles(ScanOptions{Root: root, AgentFiles: true, History: inGit, St: st})
	if err != nil {
		return ContactReport{}, err
	}
	out := ContactReport{Schema: ContactSchema, OK: rep.OK, Root: root, InGit: inGit, Mode: rep.Mode,
		Findings: []ContactFinding{}, FilesScanned: rep.FilesScanned, Revisions: rep.Revisions, Truncated: rep.Truncated}
	tracked := map[string]bool{}
	pushedFile := map[string]bool{}
	pushedCommit := map[string]bool{}
	if inGit {
		if ls, err := git.Run(root, "-c", "core.quotepath=off", "ls-files", "-z"); err == nil {
			for _, p := range strings.Split(ls, "\x00") {
				tracked[p] = true
			}
		}
	}
	for _, f := range rep.Findings {
		cf := ContactFinding{AgentFinding: f, Source: "working-tree", Tracked: tracked[f.Path]}
		if f.Commit != "" {
			cf.Source = "history"
			if _, ok := pushedCommit[f.Commit]; !ok {
				pushedCommit[f.Commit] = onRemote(root, f.Commit)
			}
			cf.Pushed = pushedCommit[f.Commit]
		} else if cf.Tracked {
			if _, ok := pushedFile[f.Path]; !ok {
				pushedFile[f.Path] = touchedOnRemote(root, f.Path)
			}
			cf.Pushed = pushedFile[f.Path]
		}
		out.Findings = append(out.Findings, cf)
	}
	out.NextSteps = nextSteps(out)
	return out, nil
}

func onRemote(root, commit string) bool {
	b, err := git.Run(root, "branch", "-r", "--contains", commit)
	return err == nil && strings.TrimSpace(b) != ""
}

func touchedOnRemote(root, rel string) bool {
	b, err := git.Run(root, "log", "--remotes", "-1", "--format=%H", "--", rel)
	return err == nil && strings.TrimSpace(b) != ""
}

func nextSteps(r ContactReport) []string {
	secrets := false
	for _, f := range r.Findings {
		if f.Severity == SevError {
			secrets = true
		}
	}
	if !secrets {
		return []string{"git incognito link   # keep private notes and agent files out of the public repo", "git incognito adapters apply   # hide agent files for the tools you use"}
	}
	return []string{
		"rotate every credential listed above, treat it as exposed (this matters most when pushed is true)",
		"git incognito link   # create the private layer for this repo",
		"git incognito adapters apply   # move agent files out of git and keep them ignored",
		"purge history hits before sharing the repo, for example with git filter-repo",
	}
}
