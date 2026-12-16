package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/git"
)

// Hook managers we recognise. Detection only picks the wording of warnings,
// the install logic depends on the hook file itself.
const (
	ManagerNone      = "none"
	ManagerPlain     = "plain"
	ManagerHusky     = "husky"
	ManagerLefthook  = "lefthook"
	ManagerPreCommit = "pre-commit"
)

// ErrTrackedHooksPath means core.hooksPath points at a folder git would
// commit. Our hook holds this machine's home path, so we never write there.
var ErrTrackedHooksPath = errors.New("core.hooksPath points at a folder that is tracked or not ignored")

const chainMark = "# git-incognito-chain:"

// HookEnv describes where hooks live for a project and what owns them.
type HookEnv struct {
	Dir       string
	HooksPath string // raw core.hooksPath, empty when unset
	Manager   string
	// Exposed is true when Dir sits inside the worktree and git would commit it.
	Exposed  bool
	Warnings []string
}

// InspectHooks resolves the effective hooks folder and who manages it.
func InspectHooks(root string) (HookEnv, error) {
	dir, err := gitPath(root, "hooks")
	if err != nil {
		return HookEnv{}, err
	}
	env := HookEnv{Dir: dir}
	env.HooksPath, _ = git.Run(root, "config", "--get", "core.hooksPath")
	env.Manager = detectManager(env.HooksPath, dir)
	if env.HooksPath == "" {
		return env, nil
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		env.Warnings = append(env.Warnings, "core.hooksPath is outside the project, so the guard would apply to every repo that shares it")
		return env, nil
	}
	rel = filepath.ToSlash(rel)
	if out, _ := git.Run(root, "ls-files", "--", rel); out != "" {
		env.Exposed = true
	} else if _, err := git.Run(root, "check-ignore", "-q", "--no-index", rel+"/pre-commit"); err != nil {
		env.Exposed = true
	}
	if !env.Exposed && env.Manager == ManagerHusky {
		env.Warnings = append(env.Warnings, "husky rewrites this folder on install, rerun git incognito link --guard after npm install or use hooks snippet husky")
	}
	return env, nil
}

func detectManager(hooksPath, dir string) string {
	if strings.Contains(filepath.ToSlash(hooksPath), ".husky") {
		return ManagerHusky
	}
	found := false
	for _, name := range []string{"pre-commit", "pre-push"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		found = true
		s := string(b)
		switch {
		case strings.Contains(s, "lefthook"):
			return ManagerLefthook
		case strings.Contains(s, "pre-commit.com") || strings.Contains(s, "INSTALL_PYTHON"):
			return ManagerPreCommit
		case strings.Contains(s, "husky"):
			return ManagerHusky
		}
	}
	if found {
		return ManagerPlain
	}
	return ManagerNone
}

// shellHook reports whether our sh block can be inlined into the hook.
func shellHook(content string) bool {
	if !strings.HasPrefix(content, "#!") {
		return true
	}
	first, _, _ := strings.Cut(content, "\n")
	fields := strings.Fields(strings.TrimPrefix(first, "#!"))
	if len(fields) == 0 {
		return true
	}
	interp := filepath.Base(fields[0])
	if interp == "env" {
		interp = ""
		for _, f := range fields[1:] {
			if !strings.HasPrefix(f, "-") {
				interp = filepath.Base(f)
				break
			}
		}
	}
	switch interp {
	case "sh", "bash", "dash", "zsh", "ksh", "ash":
		return true
	}
	return false
}

func origName(hook string) string { return hook + ".gi-orig" }

// wrapperScript runs our block, then hands the hook's args and stdin to the
// original program that was moved aside.
func wrapperScript(hook, bin, home string) string {
	return "#!/bin/sh\n" + chainMark + " " + origName(hook) + "\n" + guardBlock(hook, bin, home) +
		"exec \"$(dirname \"$0\")/" + origName(hook) + "\" \"$@\"\n"
}

func isWrapper(s string) bool { return strings.Contains(s, chainMark) }

func writeHook(p, content string) error {
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		return err
	}
	return os.Chmod(p, 0o755)
}

func installHook(dir, name, bin, home string) error {
	p := filepath.Join(dir, name)
	raw, _ := os.ReadFile(p)
	old := string(raw)
	if isWrapper(old) {
		out := wrapperScript(name, bin, home)
		if out == old {
			return nil
		}
		return writeHook(p, out)
	}
	if old != "" && !strings.Contains(old, guardStart) && !strings.Contains(old, legacyGuardMark) && !shellHook(old) {
		// Move the foreign hook aside, never overwrite it. A newer copy
		// replaces a stale one left from an earlier install.
		if err := os.Rename(p, filepath.Join(dir, origName(name))); err != nil {
			return err
		}
		return writeHook(p, wrapperScript(name, bin, home))
	}
	rest := stripGuard(old)
	block := guardBlock(name, bin, home)
	var out string
	if first, tail, ok := strings.Cut(rest, "\n"); ok && strings.HasPrefix(first, "#!") {
		out = first + "\n" + block + tail
	} else if strings.HasPrefix(rest, "#!") {
		out = rest + "\n" + block
	} else {
		out = "#!/bin/sh\n" + block + rest
	}
	if out == old {
		return nil
	}
	return writeHook(p, out)
}

// RemoveGuard drops our block from both hooks. A moved-aside original comes
// back to its place, and a hook that held only our block is deleted.
func RemoveGuard(root string) error {
	dir, err := gitPath(root, "hooks")
	if err != nil {
		return err
	}
	for _, name := range []string{"pre-commit", "pre-push"} {
		p := filepath.Join(dir, name)
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		s := string(raw)
		if isWrapper(s) {
			orig := filepath.Join(dir, origName(name))
			if _, err := os.Stat(orig); err == nil {
				if err := os.Rename(orig, p); err != nil {
					return err
				}
			} else if err := os.Remove(p); err != nil {
				return err
			}
			continue
		}
		rest := stripGuard(s)
		if rest == s {
			continue
		}
		if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), "#!/bin/sh")) == "" {
			if err := os.Remove(p); err != nil {
				return err
			}
			continue
		}
		if err := writeHook(p, rest); err != nil {
			return err
		}
	}
	return nil
}

func refusal(env HookEnv) error {
	return fmt.Errorf("%w (%s): the guard hook holds this machine's paths and would be committed. "+
		"Use `git incognito hooks snippet %s` to add the check to the manager's config instead",
		ErrTrackedHooksPath, env.HooksPath, snippetName(env.Manager))
}

func snippetName(m string) string {
	switch m {
	case ManagerLefthook, ManagerPreCommit:
		return m
	}
	return ManagerHusky
}
