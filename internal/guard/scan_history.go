package guard

import (
	"bufio"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var hunkRe = regexp.MustCompile(`^@@ -\S+ \+(\d+)`)

// scanHistory reads the added lines of every revision that touched an agent
// file, so each secret is reported at the commit that introduced it.
func scanHistory(o ScanOptions, rep *AgentReport) error {
	args := []string{"-c", "core.quotepath=off", "log", "--all", "-p", "-U0", "--no-color", "--no-ext-diff", "--no-renames",
		"-n", strconv.Itoa(o.St.HistoryCommits), "--format=%x01%H", "--"}
	args = append(args, historyPathspecs()...)
	cmd := exec.Command("git", args...)
	cmd.Dir = o.Root
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var commit, file string
	var line int
	inHunk := false
	read := 0
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64*1024), o.St.MaxFileBytes+64*1024)
	for sc.Scan() {
		t := sc.Text()
		read += len(t) + 1
		if read > o.St.HistoryBytes {
			rep.Truncated = true
			_ = cmd.Process.Kill()
			break
		}
		switch {
		case strings.HasPrefix(t, "\x01"):
			commit, file, inHunk = t[1:], "", false
			rep.Revisions++
		case strings.HasPrefix(t, "diff --git "):
			file, inHunk = "", false
		case !inHunk && strings.HasPrefix(t, "+++ b/"):
			file = t[len("+++ b/"):]
		case strings.HasPrefix(t, "@@ "):
			if m := hunkRe.FindStringSubmatch(t); m != nil {
				line, _ = strconv.Atoi(m[1])
				inHunk = true
			}
		case inHunk && file != "" && strings.HasPrefix(t, "+"):
			for _, h := range detectLine(strings.TrimRight(t[1:], "\r"), o.St) {
				rep.Findings = append(rep.Findings, AgentFinding{Kind: h.detector, Severity: SevError, Path: file, Line: line, Commit: short(commit),
					Preview: redact(h.secret), Fix: "rotate the credential first, then purge it from history (for example git filter-repo) before sharing the repo"})
			}
			line++
		}
	}
	if err := sc.Err(); err != nil {
		rep.Truncated = true
		_ = cmd.Process.Kill()
	}
	_ = cmd.Wait()
	return nil
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// historyPathspecs mirrors IsAgentPath so history and disk scans cover the same files.
func historyPathspecs() []string {
	var out []string
	for _, d := range agentDirs {
		out = append(out, ":(glob)**/"+d+"/**")
	}
	for _, f := range agentFiles {
		out = append(out, ":(glob)**/"+f)
	}
	return append(out, ":(glob)**/.github/copilot-instructions.md")
}
