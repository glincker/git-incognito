package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/fsx"
	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/policy"
	"github.com/glincker/git-incognito/internal/project"
)

func init() { commands["ci"] = cmdCI }

const (
	ciWorkflowPath = ".github/workflows/incognito-guard.yml"
	ciPolicyPath   = ".github/incognito-ci.toml"
	ciWordsEnv     = "GITINCOGNITO_CI_WORDS"
)

func cmdCI(c *Ctx, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: git incognito ci <init|check> ...")
	}
	switch args[0] {
	case "init":
		return ciInit(c, args[1:])
	case "check":
		return ciCheck(c, args[1:])
	}
	return fmt.Errorf("unknown ci command %q", args[0])
}

// ciTag picks the action ref: the running release, or the v0 line for a dev build.
func ciTag() string {
	v := currentVersion().Version
	if strings.HasPrefix(v, "v") && !strings.Contains(v, "dev") && !strings.Contains(v, "-") && !strings.Contains(v, "+") {
		return v
	}
	return "v0"
}

func ciWorkflow(tag string) string {
	version := tag
	if tag == "v0" {
		version = "latest"
	}
	return fmt.Sprintf(`# Server-side backstop for the git-incognito leak guard. See docs/guides/ci-backstop.md.
name: incognito-guard
on:
  pull_request:
  push:
permissions:
  contents: read
jobs:
  guard:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: glincker/git-incognito@%s
        env:
          GITINCOGNITO_CI_WORDS: ${{ secrets.GITINCOGNITO_CI_WORDS }}
        with:
          version: %s
          command: ci
          args: check --range ${{ github.event.pull_request.base.sha || github.event.before }}..${{ github.event.pull_request.head.sha || github.sha }}
`, tag, version)
}

// ciTemplate returns the file path and body for a provider. The non-GitHub
// templates install the pinned release with install.sh, which checks the
// download against the release checksums.
func ciTemplate(provider, tag string) (path, body string, ok bool) {
	install := "curl -fsSL https://raw.githubusercontent.com/glincker/git-incognito/" + tag + "/install.sh | sh -s -- --version " + tag
	if tag == "v0" {
		install = "curl -fsSL https://raw.githubusercontent.com/glincker/git-incognito/main/install.sh | sh"
	}
	switch provider {
	case "github":
		return ciWorkflowPath, ciWorkflow(tag), true
	case "gitlab":
		return ".gitlab-ci.yml", fmt.Sprintf(`# Server-side backstop for the git-incognito leak guard. Merge this job into your pipeline.
incognito-guard:
  image: alpine:3
  variables:
    GIT_DEPTH: "0"
  before_script:
    - apk add --no-cache git curl
    - %s
    - export PATH="$HOME/.local/bin:$PATH"
  script:
    - git-incognito ci check --range "${CI_MERGE_REQUEST_DIFF_BASE_SHA:-$CI_COMMIT_BEFORE_SHA}..$CI_COMMIT_SHA"
  rules:
    - if: $CI_PIPELINE_SOURCE == "merge_request_event"
    - if: $CI_COMMIT_BRANCH
`, install), true
	case "bitbucket":
		return "bitbucket-pipelines.yml", fmt.Sprintf(`# Server-side backstop for the git-incognito leak guard. Merge these steps into your pipelines.
clone:
  depth: full
pipelines:
  pull-requests:
    '**':
      - step:
          name: incognito-guard
          script:
            - %s
            - export PATH="$HOME/.local/bin:$PATH"
            - git-incognito ci check --range "$BITBUCKET_PR_DESTINATION_COMMIT..$BITBUCKET_COMMIT"
`, install), true
	case "azure":
		return "azure-pipelines.yml", fmt.Sprintf(`# Server-side backstop for the git-incognito leak guard. Merge these steps into your pipeline.
trigger:
  - '*'
pr:
  - '*'
pool:
  vmImage: ubuntu-latest
steps:
  - checkout: self
    fetchDepth: 0
  - script: |
      %s
      export PATH="$HOME/.local/bin:$PATH"
      base="HEAD~1"
      if [ -n "${SYSTEM_PULLREQUEST_TARGETBRANCH:-}" ]; then base="origin/${SYSTEM_PULLREQUEST_TARGETBRANCH#refs/heads/}"; fi
      git-incognito ci check --range "$base..HEAD"
    displayName: incognito-guard
`, install), true
	}
	return "", "", false
}

func ciInit(c *Ctx, args []string) error {
	fs := c.flags("ci init")
	provider := fs.String("provider", "github", "CI provider: github, gitlab, bitbucket or azure")
	write := fs.Bool("write", false, "create the provider file instead of printing it")
	tag := fs.String("tag", ciTag(), "git-incognito release to pin")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !safeRef(*tag) {
		return fmt.Errorf("tag %q is not a release name such as v0.4.0", *tag)
	}
	relPath, body, ok := ciTemplate(*provider, *tag)
	if !ok {
		return fmt.Errorf("provider %q is not supported, use github, gitlab, bitbucket or azure", *provider)
	}
	if !*write {
		c.Emit(map[string]any{"ok": true, "path": relPath, "workflow": body}, strings.TrimRight(body, "\n"))
		return nil
	}
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return errors.New("ci init --write must run inside a git repository")
	}
	dest := filepath.Join(info.Root, filepath.FromSlash(relPath))
	dir := filepath.Dir(dest)
	for _, d := range []string{filepath.Join(info.Root, ".github"), dir} {
		if fi, err := os.Lstat(d); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink, not writing through it", d)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s already exists, not overwriting it", relPath)
		}
		return err
	}
	if _, err := f.WriteString(body); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	c.Emit(map[string]any{"ok": true, "path": relPath, "written": true}, "wrote "+relPath)
	return nil
}

func safeRef(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// ciScanner builds the rules a runner can apply without notes or an index:
// the built-in notes path rule, the committed policy file and the words env.
func ciScanner(root, policyFile string) (*guard.Scanner, error) {
	sc := &guard.Scanner{Th: guard.ThresholdsFromEnv(), Managed: []string{"CLAUDE.local.md"}}
	if policyFile == "" {
		policyFile = filepath.Join(root, filepath.FromSlash(ciPolicyPath))
	}
	layer, issues, err := policy.LoadFile("ci", policyFile)
	if err != nil {
		return nil, err
	}
	for _, is := range issues {
		if is.Severity == policy.Error {
			return nil, fmt.Errorf("policy file: %s", is.String())
		}
	}
	if layer != nil {
		eff := policy.Merge(layer)
		sc.Block = eff.GuardBlock()
		sc.Words = eff.List("guard.words")
	}
	for _, w := range strings.Split(envvar.Get(ciWordsEnv), ",") {
		if w = strings.TrimSpace(w); w != "" {
			sc.Words = append(sc.Words, w)
		}
	}
	return sc, nil
}

func ciCheck(c *Ctx, args []string) error {
	fs := c.flags("ci check")
	rng := fs.String("range", "", "scan commits in <base>..<head> (required)")
	pol := fs.String("policy", "", "policy file (default "+ciPolicyPath+")")
	sarif := fs.String("sarif", "", "also write a SARIF 2.1.0 log to this file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *rng == "" {
		return errors.New("ci check needs --range <base>..<head>")
	}
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return errors.New("ci check must run inside a git repository")
	}
	sc, err := ciScanner(info.Root, *pol)
	if err != nil {
		return err
	}
	rep := guard.Report{Schema: guard.ReportSchema, Mode: "ci-range", Index: "none", Findings: []guard.Finding{}}
	found, err := scanRangeWith(info.Root, sc, *rng, func(msg, path, ref string, files []guard.File) []guard.Finding {
		st := guard.ScanSettingsFromEnv()
		if files == nil {
			return guard.DetectText(msg, path, ref, st)
		}
		return guard.DetectAdded(files, ref, st)
	})
	if err != nil {
		return err
	}
	rep.Findings = append(rep.Findings, found...)
	rep.Findings = guard.Stamp(rep.Findings)
	rep.OK = len(rep.Findings) == 0
	if err := writeSARIFFile(*sarif, rep); err != nil {
		return err
	}
	return emitReport(c, rep)
}

// scanRangeWith runs the normal range rules, then extra on the message and on
// the added lines of every commit. A zero or empty base scans the commits not
// on any remote branch.
func scanRangeWith(root string, sc *guard.Scanner, rng string, extra func(msg, path, ref string, files []guard.File) []guard.Finding) ([]guard.Finding, error) {
	out, err := scanRange(root, sc, rng)
	if err != nil {
		return nil, err
	}
	base, head, _ := strings.Cut(rng, "..")
	var revs string
	if base == "" || base == zeroSHA {
		revs, err = gitq(root, "rev-list", "--reverse", head, "--not", "--remotes", "--")
	} else {
		revs, err = gitq(root, "rev-list", "--reverse", base+".."+head, "--")
	}
	if err != nil {
		return nil, err
	}
	ctx, stop := fsx.SignalContext(context.Background())
	defer stop()
	for _, sha := range strings.Fields(revs) {
		ref := sha[:min(12, len(sha))]
		msg, err := gitq(root, "log", "-1", "--format=%B", sha, "--")
		if err != nil {
			return nil, err
		}
		files, err := guard.DiffFiles(ctx, root, "show", "-m", "--first-parent", "--format=", "-U0", "--no-color", "--no-ext-diff", "--no-renames", "--diff-filter=ACMRT", sha, "--")
		if err != nil {
			return nil, fmt.Errorf("diff scan failed at %s, blocking: %w", ref, err)
		}
		out = append(out, extra(msg, "", ref, nil)...)
		out = append(out, extra("", "", ref, files)...)
	}
	return out, nil
}
