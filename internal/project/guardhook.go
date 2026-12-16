package project

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/envvar"
)

const (
	legacyGuardMark = "# gitincognitor-guard"
	guardStart      = "# git-incognito-guard:start v2"
	guardEnd        = "# git-incognito-guard:end"
)

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// guardBlock fails closed: when no binary can be found the hook refuses unless
// the owner set GITINCOGNITO_GUARD_ALLOW_MISSING=1. The pre-push variant
// reads the ref lines git feeds on stdin, so it must come before any other
// hook code that also reads stdin.
func guardBlock(hook, bin, home string) string {
	env := ""
	if home != "" {
		env = "GITINCOGNITO_HOME=" + shQuote(home) + " "
	}
	run := env + `"$gi_bin" guard check --staged || exit $?`
	if hook == "pre-push" {
		run = `while read -r gi_lref gi_lsha gi_rref gi_rsha; do
    case "$gi_lsha" in ''|0000000000000000000000000000000000000000) continue ;; esac
    ` + env + `"$gi_bin" guard check --range "$gi_rsha..$gi_lsha" || exit $?
  done`
	}
	return fmt.Sprintf(`%s
gi_bin=
if [ -x %s ]; then gi_bin=%s; else gi_bin=$(command -v git-incognito 2>/dev/null || true); fi
if [ -z "$gi_bin" ]; then
  echo 'git-incognito: binary not found, the leak guard cannot run' >&2
  if [ "${GITINCOGNITO_GUARD_ALLOW_MISSING:-${GITINCOGNITOR_GUARD_ALLOW_MISSING:-0}}" != 1 ]; then
    echo 'git-incognito: install it, or set GITINCOGNITO_GUARD_ALLOW_MISSING=1 to skip this check' >&2
    exit 1
  fi
else
  %s
fi
%s
`, guardStart, shQuote(bin), shQuote(bin), run, guardEnd)
}

// stripGuard removes our current block and the old v1 block, wherever they sit.
func stripGuard(s string) string {
	for {
		i := strings.Index(s, guardStart)
		j := strings.Index(s, guardEnd)
		if i < 0 || j < i {
			break
		}
		s = s[:i] + strings.TrimPrefix(s[j+len(guardEnd):], "\n")
	}
	for {
		i := strings.Index(s, legacyGuardMark)
		if i < 0 {
			break
		}
		end := len(s)
		if k := strings.Index(s[i:], "\nfi\n"); k >= 0 {
			end = i + k + len("\nfi\n")
		}
		s = s[:i] + s[end:]
	}
	return s
}

// InstallGuard writes or upgrades the pre-commit and pre-push hooks. The v1
// marker is recognised and replaced, so reruns never duplicate a block.
func InstallGuard(root, bin string) error {
	dir, err := gitPath(root, "hooks")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	home := envvar.Get("GITINCOGNITO_HOME")
	for _, name := range []string{"pre-commit", "pre-push"} {
		p := filepath.Join(dir, name)
		old, _ := os.ReadFile(p)
		rest := stripGuard(string(old))
		block := guardBlock(name, bin, home)
		var out string
		if first, tail, ok := strings.Cut(rest, "\n"); ok && strings.HasPrefix(first, "#!") {
			out = first + "\n" + block + tail
		} else if strings.HasPrefix(rest, "#!") {
			out = rest + "\n" + block
		} else {
			out = "#!/bin/sh\n" + block + rest
		}
		if out == string(old) {
			continue
		}
		if err := os.WriteFile(p, []byte(out), 0o755); err != nil {
			return err
		}
		if err := os.Chmod(p, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// Guard hook states for doctor.
const (
	HookOK      = "ok"
	HookLegacy  = "legacy"
	HookMissing = "missing"
)

func GuardHookState(root string) string {
	dir, err := gitPath(root, "hooks")
	if err != nil {
		return HookMissing
	}
	state := HookOK
	for _, name := range []string{"pre-commit", "pre-push"} {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		switch {
		case strings.Contains(string(b), guardStart):
		case strings.Contains(string(b), legacyGuardMark):
			state = HookLegacy
		default:
			return HookMissing
		}
	}
	return state
}
