package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func init() { commands["demo"] = cmdDemo }

// demoNote is invented text, long enough to be fingerprinted by the guard.
const demoNote = `Launch plan for the unreleased gizmo, draft four, not for customers.
The pricing tier is 41 dollars per seat, kept internal until the board signs off.
Owner of the migration is the infra team, deadline is the third week of March.
Risks: the vendor contract renews in May and the discount may not carry over.
We agreed to tell partners only after the security review finishes next quarter.
`

type demoStep struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type demoReport struct {
	Schema  int        `json:"schema"`
	OK      bool       `json:"ok"`
	Blocked bool       `json:"blocked"`
	Kept    bool       `json:"kept"`
	Dir     string     `json:"dir,omitempty"`
	Millis  int64      `json:"millis"`
	Steps   []demoStep `json:"steps"`
}

// withDemoEnv points HOME, the state dir and git config at the throwaway
// folder so the user's real setup is never read or written. It returns a restore func.
func withDemoEnv(root string) func() {
	set := map[string]string{
		"HOME":                root,
		"GITINCOGNITO_HOME":   filepath.Join(root, "state"),
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     "demo",
		"GIT_AUTHOR_EMAIL":    "demo@example.invalid",
		"GIT_COMMITTER_NAME":  "demo",
		"GIT_COMMITTER_EMAIL": "demo@example.invalid",
	}
	old := map[string]*string{}
	for k, v := range set {
		if p, ok := os.LookupEnv(k); ok {
			pv := p
			old[k] = &pv
		} else {
			old[k] = nil
		}
		_ = os.Setenv(k, v)
	}
	return func() {
		for k, p := range old {
			if p == nil {
				_ = os.Unsetenv(k)
			} else {
				_ = os.Setenv(k, *p)
			}
		}
	}
}

func cmdDemo(c *Ctx, args []string) error {
	fs := c.flags("demo")
	keep := fs.Bool("keep", false, "keep the temp folder after the demo")
	if err := fs.Parse(args); err != nil {
		return err
	}
	start := time.Now()
	root, err := os.MkdirTemp("", "gitincognito-demo-")
	if err != nil {
		return err
	}
	if r, e := filepath.EvalSymlinks(root); e == nil {
		root = r
	}
	if !*keep {
		defer os.RemoveAll(root)
	}
	defer withDemoEnv(root)()

	proj := filepath.Join(root, "project")
	remote := filepath.Join(root, "remote.git")
	rep := &demoReport{Schema: 1, Kept: *keep}
	step := func(name string, ok bool, detail string) {
		rep.Steps = append(rep.Steps, demoStep{name, ok, detail})
		if !c.JSON {
			mark := "ok  "
			if !ok {
				mark = "FAIL"
			}
			fmt.Fprintf(c.Out, "[%s] %s: %s\n", mark, name, detail)
		}
	}
	finish := func(failure error) error {
		rep.Millis = time.Since(start).Milliseconds()
		rep.OK = failure == nil && rep.Blocked
		if *keep {
			rep.Dir = root
		}
		if c.JSON {
			_ = json.NewEncoder(c.Out).Encode(rep)
		} else if failure == nil {
			if *keep {
				fmt.Fprintf(c.Out, "kept %s (delete it when done)\n", root)
			} else {
				fmt.Fprintln(c.Out, "cleaned up the temp folder; your own config was not touched")
			}
		}
		if failure != nil {
			return quietExit{ExitError}
		}
		if !rep.Blocked {
			return quietExit{ExitUnsafe}
		}
		return nil
	}

	gitRun := func(dir string, a ...string) (string, error) {
		cmd := exec.Command("git", a...)
		cmd.Dir = dir
		var b bytes.Buffer
		cmd.Stdout, cmd.Stderr = &b, &b
		err := cmd.Run()
		return strings.TrimSpace(b.String()), err
	}
	for _, d := range []string{proj, remote} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	if out, err := gitRun(proj, "init", "-q", "-b", "main"); err != nil {
		step("create project", false, out)
		return finish(err)
	}
	if out, err := gitRun(remote, "init", "-q", "--bare"); err != nil {
		step("create project", false, out)
		return finish(err)
	}
	_, _ = gitRun(proj, "commit", "-q", "--allow-empty", "-m", "init")
	step("create project", true, "a throwaway git repo with a local bare remote, no network")

	sub := func(name string, a ...string) bool {
		var o, e bytes.Buffer
		code := RunIn(proj, a, &o, &e)
		if code != 0 {
			step(name, false, strings.TrimSpace(e.String()+o.String()))
			return false
		}
		return true
	}
	if !sub("init", "init", "--remote", remote) {
		return finish(fmt.Errorf("init failed"))
	}
	if !sub("link", "link", "--guard") {
		return finish(fmt.Errorf("link failed"))
	}
	step("link", true, "private layer in .incognito/, guard hooks installed")

	if err := os.WriteFile(filepath.Join(proj, ".incognito", "plan.md"), []byte(demoNote), 0o600); err != nil {
		return err
	}
	if !sub("index", "guard", "index") {
		return finish(fmt.Errorf("index failed"))
	}
	step("private note", true, "planted .incognito/plan.md (5 lines, never committed to the project)")

	if err := os.WriteFile(filepath.Join(proj, "CHANGELOG.md"), []byte(demoNote), 0o600); err != nil {
		return err
	}
	if out, err := gitRun(proj, "add", "CHANGELOG.md"); err != nil {
		step("stage a leak", false, out)
		return finish(err)
	}
	step("stage a leak", true, "pasted the note into CHANGELOG.md and staged it")

	var o, e bytes.Buffer
	code := RunIn(proj, []string{"guard", "check", "--staged", "--json"}, &o, &e)
	var gr struct {
		OK       bool `json:"ok"`
		Findings []struct {
			Kind, Path, Detail string
		} `json:"findings"`
	}
	if err := json.Unmarshal(o.Bytes(), &gr); err != nil {
		step("guard check", false, "unreadable guard report")
		return finish(err)
	}
	if code == ExitUnsafe && !gr.OK && len(gr.Findings) > 0 {
		f := gr.Findings[0]
		rep.Blocked = true
		step("guard check", true, fmt.Sprintf("BLOCKED: [%s] %s: %s (exit %d)", f.Kind, f.Path, f.Detail, code))
	} else {
		step("guard check", false, fmt.Sprintf("the leak was not blocked (exit %d)", code))
	}
	return finish(nil)
}
