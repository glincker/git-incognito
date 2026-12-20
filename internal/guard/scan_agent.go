package guard

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
)

// AgentScanSchema is the version of the JSON report of `guard scan`.
const AgentScanSchema = 1

// Severities.
const (
	SevError = "error"
	SevWarn  = "warn"
)

// KindBroadAllow is the structural finding for an over-broad allow rule.
const KindBroadAllow = "broad-allow-rule"

type AgentFinding struct {
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Line     int    `json:"line,omitempty"`
	Commit   string `json:"commit,omitempty"`
	Context  string `json:"context,omitempty"`
	Preview  string `json:"preview,omitempty"`
	Fix      string `json:"fix"`
}

type AgentReport struct {
	Schema       int            `json:"schema"`
	OK           bool           `json:"ok"`
	Mode         string         `json:"mode"`
	Findings     []AgentFinding `json:"findings"`
	FilesScanned int            `json:"files_scanned"`
	Revisions    int            `json:"revisions_scanned,omitempty"`
	Truncated    bool           `json:"truncated,omitempty"`
}

// ScanOptions selects what the scan looks at. It never writes anything.
type ScanOptions struct {
	Root       string
	AgentFiles bool
	History    bool
	Staged     bool
	Paths      []string
	St         ScanSettings
}

var (
	agentDirs  = []string{".claude", ".cursor", ".codex", ".agents", ".windsurf", ".continue", ".roo", ".clinerules"}
	agentFiles = []string{"CLAUDE.md", "CLAUDE.local.md", "AGENTS.md", "AGENTS.override.md", "GEMINI.md", ".mcp.json", ".cursorrules", ".windsurfrules", ".clinerules"}
	notesDir   = ".incognito"
	skipDirs   = map[string]bool{".git": true, "node_modules": true}
	safeArgRe  = regexp.MustCompile(`^[A-Za-z0-9_./@%+=:,-]+$`)
)

// IsAgentPath says whether a repo-relative slash path is an agent config file.
func IsAgentPath(p string) bool {
	segs := strings.Split(p, "/")
	for _, s := range segs[:len(segs)-1] {
		for _, d := range agentDirs {
			if s == d {
				return true
			}
		}
	}
	base := segs[len(segs)-1]
	for _, f := range agentFiles {
		if base == f {
			return true
		}
	}
	return p == ".github/copilot-instructions.md" || strings.HasSuffix(p, "/.github/copilot-instructions.md")
}

func isSettings(p string) bool {
	base := path.Base(p)
	if !strings.HasPrefix(base, "settings") || !strings.HasSuffix(base, ".json") {
		return false
	}
	return strings.Contains("/"+p, "/.claude/")
}

// ScanAgentFiles runs the requested modes and merges the findings.
func ScanAgentFiles(o ScanOptions) (AgentReport, error) {
	rep := AgentReport{Schema: AgentScanSchema, Findings: []AgentFinding{}}
	inGit := false
	if _, err := git.Run(o.Root, "rev-parse", "--git-dir"); err == nil {
		inGit = true
	}
	if (o.History || o.Staged) && !inGit {
		return rep, errors.New("--history and --staged need a git repository")
	}
	tracked := map[string]bool{}
	if inGit {
		if out, err := git.Run(o.Root, "-c", "core.quotepath=off", "ls-files", "-z"); err == nil {
			for _, p := range strings.Split(out, "\x00") {
				tracked[p] = true
			}
		}
	}
	var modes []string
	if o.Staged {
		modes = append(modes, "staged")
		if err := scanStagedAgent(o, &rep); err != nil {
			return rep, err
		}
	} else if o.AgentFiles || !o.History {
		modes = append(modes, "agent-files")
		if err := scanDisk(o, inGit, tracked, &rep); err != nil {
			return rep, err
		}
	}
	if o.History {
		modes = append(modes, "history")
		if err := scanHistory(o, &rep); err != nil {
			return rep, err
		}
	}
	rep.Mode = strings.Join(modes, "+")
	sort.SliceStable(rep.Findings, func(i, j int) bool {
		a, b := rep.Findings[i], rep.Findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Commit != b.Commit {
			return a.Commit < b.Commit
		}
		return a.Line < b.Line
	})
	rep.OK = true
	for _, f := range rep.Findings {
		if f.Severity == SevError {
			rep.OK = false
		}
	}
	return rep, nil
}

func scanDisk(o ScanOptions, inGit bool, tracked map[string]bool, rep *AgentReport) error {
	files, trunc := discover(o, inGit)
	rep.Truncated = trunc
	for _, rel := range files {
		data, ok := readCapped(filepath.Join(o.Root, filepath.FromSlash(rel)), o.St.MaxFileBytes)
		if !ok {
			continue
		}
		rep.FilesScanned++
		rep.Findings = append(rep.Findings, scanContent(rel, data, o.St, tracked[rel], "")...)
	}
	return nil
}

func scanStagedAgent(o ScanOptions, rep *AgentReport) error {
	out, err := git.Run(o.Root, "-c", "core.quotepath=off", "diff", "--cached", "--name-only", "-z", "--no-renames", "--diff-filter=ACMRT")
	if err != nil {
		return err
	}
	extra := cleanPaths(o.Paths)
	for _, rel := range strings.Split(out, "\x00") {
		if rel == "" || !(IsAgentPath(rel) || underAny(rel, extra)) {
			continue
		}
		body, err := git.Run(o.Root, "-c", "core.quotepath=off", "show", ":"+rel)
		if err != nil || len(body) > o.St.MaxFileBytes || strings.ContainsRune(body, 0) {
			continue
		}
		rep.FilesScanned++
		for _, f := range scanContent(rel, []byte(body), o.St, true, "") {
			if f.Severity == SevError {
				f.Fix = "git restore --staged " + shQuote(rel) + ", remove the secret, and rotate it if it was ever shared"
			}
			rep.Findings = append(rep.Findings, f)
		}
	}
	return nil
}

func underAny(rel string, roots []string) bool {
	for _, r := range roots {
		if rel == r || strings.HasPrefix(rel, r+"/") {
			return true
		}
	}
	return false
}

func cleanPaths(in []string) []string {
	var out []string
	for _, p := range in {
		p = path.Clean(filepath.ToSlash(strings.TrimSpace(p)))
		if p != "." && p != "" && !strings.HasPrefix(p, "../") && p != ".." && !path.IsAbs(p) {
			out = append(out, p)
		}
	}
	return out
}

// discover lists agent files on disk, symlinks never followed.
func discover(o ScanOptions, inGit bool) ([]string, bool) {
	set := map[string]bool{}
	trunc := false
	add := func(rel string) {
		if len(set) >= o.St.MaxFiles {
			trunc = true
			return
		}
		set[rel] = true
	}
	walk := func(rel string) {
		root := filepath.Join(o.Root, filepath.FromSlash(rel))
		if li, err := os.Lstat(root); err != nil || li.Mode()&os.ModeSymlink != 0 {
			return
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if skipDirs[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type().IsRegular() {
				if r, err := filepath.Rel(o.Root, p); err == nil {
					add(filepath.ToSlash(r))
				}
			}
			return nil
		})
	}
	if len(o.Paths) > 0 {
		rootReal, _ := filepath.EvalSymlinks(o.Root)
		for _, rel := range cleanPaths(o.Paths) {
			real, err := filepath.EvalSymlinks(filepath.Join(o.Root, filepath.FromSlash(rel)))
			if err != nil || !within(rootReal, real) {
				continue
			}
			walk(rel)
		}
		return sortedKeys(set), trunc
	}
	for _, d := range append(append([]string{}, agentDirs...), notesDir) {
		walk(d)
	}
	for _, f := range append(append([]string{}, agentFiles...), ".github/copilot-instructions.md") {
		if li, err := os.Lstat(filepath.Join(o.Root, f)); err == nil && li.Mode().IsRegular() {
			add(f)
		}
	}
	if inGit {
		if out, err := git.Run(o.Root, "-c", "core.quotepath=off", "ls-files", "-z", "--cached", "--others", "--exclude-standard"); err == nil {
			for _, p := range strings.Split(out, "\x00") {
				if p != "" && IsAgentPath(p) {
					if li, err := os.Lstat(filepath.Join(o.Root, filepath.FromSlash(p))); err == nil && li.Mode().IsRegular() {
						add(p)
					}
				}
			}
		}
	}
	return sortedKeys(set), trunc
}

func within(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func readCapped(p string, max int) ([]byte, bool) {
	li, err := os.Lstat(p)
	if err != nil || !li.Mode().IsRegular() || li.Size() > int64(max) {
		return nil, false
	}
	b, err := os.ReadFile(p)
	if err != nil || bytes.IndexByte(b, 0) >= 0 {
		return nil, false
	}
	return b, true
}

const broadFix = "narrow the rule to the exact command or host, for example Bash(curl https://api.example.com/*)"

func secretFix(rel string, tracked bool) string {
	if tracked {
		return "rotate the credential, then: git rm --cached " + shQuote(rel) + " and git incognito adopt " + shQuote(rel)
	}
	return "rotate the credential and keep the file out of git: git incognito adopt " + shQuote(rel)
}

func shQuote(s string) string {
	if safeArgRe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

var broadRuleRe = regexp.MustCompile(`^Bash\((?:\*|:\*|(?:curl|wget|ssh|sshpass|scp)(?:[ :]\*)?)\)$`)

func broadRule(r string) bool {
	r = strings.TrimSpace(r)
	return r == "Bash" || broadRuleRe.MatchString(r)
}

func encodeJSONString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSpace(b.String())
}

// scanContent checks one file body: secrets per line, plus structural
// checks when it is a Claude settings file.
func scanContent(rel string, data []byte, st ScanSettings, tracked bool, commit string) []AgentFinding {
	lines := strings.Split(string(data), "\n")
	var allow, broad []string
	if isSettings(rel) {
		var doc struct {
			Permissions struct {
				Allow []string `json:"allow"`
			} `json:"permissions"`
		}
		if json.Unmarshal(data, &doc) == nil {
			for _, r := range doc.Permissions.Allow {
				enc := encodeJSONString(r)
				allow = append(allow, enc)
				if broadRule(r) {
					broad = append(broad, enc)
				}
			}
		}
	}
	hasAny := func(line string, encs []string) bool {
		for _, e := range encs {
			if strings.Contains(line, e) {
				return true
			}
		}
		return false
	}
	var out []AgentFinding
	for i, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		ctx := ""
		if hasAny(line, allow) {
			ctx = "allow-rule"
		}
		for _, h := range detectLine(line, st) {
			out = append(out, AgentFinding{Kind: h.detector, Severity: SevError, Path: rel, Line: i + 1, Commit: commit, Context: ctx, Preview: redact(h.secret), Fix: secretFix(rel, tracked)})
		}
		if hasAny(line, broad) {
			out = append(out, AgentFinding{Kind: KindBroadAllow, Severity: SevWarn, Path: rel, Line: i + 1, Context: "allow-rule", Fix: broadFix})
		}
	}
	return out
}
