package incognito

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/cli"
)

// Sentinel errors. Use errors.Is.
var (
	// ErrNotGitRepo means the path is not inside a git repository.
	ErrNotGitRepo = errors.New("incognito: not a git repository")
	// ErrNotLinked means the repository has no private layer yet (run `git incognito link`).
	ErrNotLinked = errors.New("incognito: project is not linked")
	// ErrInvalidInput means an argument was empty or not accepted.
	ErrInvalidInput = errors.New("incognito: invalid input")
	// ErrCommand wraps any other failure reported by the engine.
	ErrCommand = errors.New("incognito: command failed")
)

// Project is one repository. It is safe to use from several goroutines as long
// as the calls do not write the same project at once.
type Project struct {
	root string
	home string
}

// Option configures Open.
type Option func(*Project)

// WithHome sets the state directory instead of $GITINCOGNITO_HOME or ~/.incognito.
func WithHome(dir string) Option { return func(p *Project) { p.home = dir } }

// Open returns a Project for the repository that contains path.
func Open(path string, opts ...Option) (*Project, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: empty path", ErrInvalidInput)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("%w: %s is not a directory", ErrInvalidInput, path)
	}
	p := &Project{root: abs, home: cli.Home()}
	for _, o := range opts {
		o(p)
	}
	return p, nil
}

// Root is the absolute path the project was opened at.
func (p *Project) Root() string { return p.root }

// Finding is one guard finding. Detail never echoes a private word or note text.
type Finding struct {
	Kind   string `json:"kind"`
	Path   string `json:"path,omitempty"`
	Ref    string `json:"ref,omitempty"`
	Detail string `json:"detail"`
}

// CheckReport is the result of a leak check.
type CheckReport struct {
	OK       bool      `json:"ok"`
	Mode     string    `json:"mode"`
	Index    string    `json:"index"`
	Findings []Finding `json:"findings"`
}

// TextKind says what a piece of text is, so findings can name it.
type TextKind string

// Text kinds accepted by CheckText.
const (
	KindText      TextKind = "text"
	KindCommitMsg TextKind = "commit-msg"
	KindPRBody    TextKind = "pr-body"
	KindCommand   TextKind = "command"
)

// exec runs one engine command in dir and returns stdout. A non-zero exit that
// still printed a JSON report is returned as out with code, not as an error.
func (p *Project) exec(ctx context.Context, stdin string, args ...string) (out []byte, code int, err error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	var o, e bytes.Buffer
	code = cli.Execute(p.home, p.root, args, strings.NewReader(stdin), &o, &e)
	return o.Bytes(), code, nil
}

// failure turns an engine error envelope into a sentinel error.
func failure(out []byte, code int) error {
	var env struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(out, &env) != nil || env.Error == "" {
		return fmt.Errorf("%w: exit code %d", ErrCommand, code)
	}
	switch {
	case strings.Contains(env.Error, "is not linked"):
		return fmt.Errorf("%w: %s", ErrNotLinked, env.Error)
	case strings.Contains(env.Error, "inside a git repository"):
		return fmt.Errorf("%w: %s", ErrNotGitRepo, env.Error)
	case strings.Contains(env.Error, "unknown --kind") || strings.Contains(env.Error, "larger than"):
		return fmt.Errorf("%w: %s", ErrInvalidInput, env.Error)
	}
	return fmt.Errorf("%w: %s", ErrCommand, env.Error)
}

func decode(out []byte, code int, v any) error {
	if code != 0 && code != 2 {
		return failure(out, code)
	}
	var probe struct {
		OK    *bool  `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(out, &probe); err == nil && probe.Error != "" {
		return failure(out, code)
	}
	if err := json.Unmarshal(out, v); err != nil {
		return fmt.Errorf("%w: unreadable output: %v", ErrCommand, err)
	}
	return nil
}

// CheckText scans outgoing text (a commit message, a PR body, a command) for
// block words and fragments of private notes.
func (p *Project) CheckText(ctx context.Context, text string, kind TextKind) (*CheckReport, error) {
	if kind == "" {
		kind = KindText
	}
	out, code, err := p.exec(ctx, text, "guard", "check", "--stdin", "--kind", string(kind))
	if err != nil {
		return nil, err
	}
	var r CheckReport
	if err := decode(out, code, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// CheckStaged scans the staged changes of the repository.
func (p *Project) CheckStaged(ctx context.Context) (*CheckReport, error) {
	return p.checkArgs(ctx, "guard", "check", "--staged")
}

// CheckRange scans the commits in base..head.
func (p *Project) CheckRange(ctx context.Context, base, head string) (*CheckReport, error) {
	if head == "" || strings.HasPrefix(base, "-") || strings.HasPrefix(head, "-") {
		return nil, fmt.Errorf("%w: range needs a head and no leading dash", ErrInvalidInput)
	}
	return p.checkArgs(ctx, "guard", "check", "--range", base+".."+head)
}

func (p *Project) checkArgs(ctx context.Context, args ...string) (*CheckReport, error) {
	out, code, err := p.exec(ctx, "", args...)
	if err != nil {
		return nil, err
	}
	var r CheckReport
	if err := decode(out, code, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// ScanFinding is one secret finding. Preview is redacted by the engine.
type ScanFinding struct {
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Line     int    `json:"line,omitempty"`
	Commit   string `json:"commit,omitempty"`
	Context  string `json:"context,omitempty"`
	Preview  string `json:"preview,omitempty"`
	Fix      string `json:"fix"`
}

// ScanReport is the result of a secret scan.
type ScanReport struct {
	OK           bool          `json:"ok"`
	Mode         string        `json:"mode"`
	Findings     []ScanFinding `json:"findings"`
	FilesScanned int           `json:"files_scanned"`
	Truncated    bool          `json:"truncated,omitempty"`
}

// ScanOptions selects what Scan reads. With no fields set it scans the agent
// config files on disk.
type ScanOptions struct {
	// Paths adds files or folders, relative to the project root.
	Paths []string
	// Staged scans the staged versions only.
	Staged bool
	// History scans every revision of the agent files. Not with Staged.
	History bool
}

// Scan looks for secrets in agent config files and the given paths.
func (p *Project) Scan(ctx context.Context, o ScanOptions) (*ScanReport, error) {
	if o.Staged && o.History {
		return nil, fmt.Errorf("%w: Staged and History are exclusive", ErrInvalidInput)
	}
	args := []string{"guard", "scan"}
	if o.Staged {
		args = append(args, "--staged")
	}
	if o.History {
		args = append(args, "--history")
	}
	for _, path := range o.Paths {
		if path == "" || strings.HasPrefix(path, "-") {
			return nil, fmt.Errorf("%w: bad path %q", ErrInvalidInput, path)
		}
	}
	if len(o.Paths) > 0 {
		args = append(args, "--paths", strings.Join(o.Paths, ","))
	}
	out, code, err := p.exec(ctx, "", args...)
	if err != nil {
		return nil, err
	}
	var r ScanReport
	if err := decode(out, code, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// Status describes the private layer of one project.
type Status struct {
	Name      string   `json:"name"`
	Path      string   `json:"path"`
	Linked    bool     `json:"linked"`
	Dirty     bool     `json:"dirty"`
	Hidden    bool     `json:"hidden,omitempty"`
	Ahead     int      `json:"ahead"`
	Behind    int      `json:"behind"`
	Diverged  bool     `json:"diverged"`
	Merging   bool     `json:"merging,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
	LastSync  string   `json:"last_sync,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// Status reports sync state. It returns ErrNotLinked for an unlinked repository.
func (p *Project) Status(ctx context.Context) (*Status, error) {
	out, code, err := p.exec(ctx, "", "status")
	if err != nil {
		return nil, err
	}
	var rows []Status
	if code != 0 {
		return nil, failure(out, code)
	}
	if err := json.Unmarshal(out, &rows); err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("%w: unreadable status", ErrCommand)
	}
	return &rows[0], nil
}

// PackItem is one section chosen for a context pack.
type PackItem struct {
	Path    string `json:"path"`
	Heading string `json:"heading,omitempty"`
	Line    int    `json:"line"`
	Tier    string `json:"tier"`
	Tokens  int    `json:"tokens"`
	Text    string `json:"text"`
}

// Pack is a context pack for one task.
type Pack struct {
	Task       string     `json:"task,omitempty"`
	Budget     int        `json:"budget"`
	UsedTokens int        `json:"used_tokens"`
	Sections   int        `json:"sections_indexed"`
	Candidates int        `json:"candidates"`
	Items      []PackItem `json:"items"`
}

// Markdown renders the pack body the way the CLI prints it.
func (k *Pack) Markdown() string {
	var b strings.Builder
	for _, it := range k.Items {
		b.WriteString(it.Text)
	}
	return b.String()
}

// Pack selects the notes most relevant to task within budget tokens. Budget 0
// uses the engine default ($GITINCOGNITO_PACK_BUDGET).
func (p *Project) Pack(ctx context.Context, task string, budget int) (*Pack, error) {
	task = strings.TrimSpace(task)
	if task == "" || budget < 0 {
		return nil, fmt.Errorf("%w: task is empty or budget is negative", ErrInvalidInput)
	}
	args := []string{"pack", "--budget", fmt.Sprint(budget), "--format", "json", "--", task}
	out, code, err := p.exec(ctx, "", args...)
	if err != nil {
		return nil, err
	}
	var r Pack
	if err := decode(out, code, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// IndexInfo describes a rebuilt fingerprint index.
type IndexInfo struct {
	Project      string   `json:"project"`
	Fingerprints int      `json:"fingerprints"`
	Keyed        bool     `json:"keyed"`
	Notes        int      `json:"notes"`
	Skipped      []string `json:"skipped"`
}

// Index rebuilds the guard fingerprint index from the notes.
func (p *Project) Index(ctx context.Context) (*IndexInfo, error) { return p.index(ctx, "--keyed") }

// Reindex rebuilds the index with a new project key.
func (p *Project) Reindex(ctx context.Context) (*IndexInfo, error) { return p.index(ctx, "--rekey") }

func (p *Project) index(ctx context.Context, flag string) (*IndexInfo, error) {
	out, code, err := p.exec(ctx, "", "guard", "index", flag)
	if err != nil {
		return nil, err
	}
	var r IndexInfo
	if err := decode(out, code, &r); err != nil {
		return nil, err
	}
	return &r, nil
}
