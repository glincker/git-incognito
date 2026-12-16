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
	pre, post := "", ""
	if hook == "pre-push" {
		// Buffer stdin so later hooks in this file (git-lfs) still get the ref
		// lines. External tools are used only once the binary is known to exist,
		// so a missing binary still fails closed on a bare PATH.
		pre = "gi_in=\n"
		post = `if [ -n "$gi_in" ]; then exec < "$gi_in"; rm -f "$gi_in"; fi
`
		run = `gi_in=$(mktemp "${TMPDIR:-/tmp}/gi-push.XXXXXX") || exit 1
  cat > "$gi_in"
  while read -r gi_lref gi_lsha gi_rref gi_rsha; do
    case "$gi_lsha" in ''|0000000000000000000000000000000000000000) continue ;; esac
    ` + env + `"$gi_bin" guard check --range "$gi_rsha..$gi_lsha" || { gi_rc=$?; rm -f "$gi_in"; exit $gi_rc; }
  done < "$gi_in"`
	}
	return fmt.Sprintf(`%s
%sgi_bin=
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
%s%s
`, guardStart, pre, shQuote(bin), shQuote(bin), run, post, guardEnd)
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
// marker is recognised and replaced, so reruns never duplicate a block. Other
// hooks in the same file keep running (see hookmgr.go), and a hooks folder
// that git would commit is refused.
func InstallGuard(root, bin string) error {
	_, err := InstallGuardReport(root, bin)
	return err
}

// InstallGuardReport is InstallGuard plus what it found about the hook setup.
func InstallGuardReport(root, bin string) (HookEnv, error) {
	env, err := InspectHooks(root)
	if err != nil {
		return env, err
	}
	if env.Exposed {
		return env, refusal(env)
	}
	if err := os.MkdirAll(env.Dir, 0o755); err != nil {
		return env, err
	}
	home := envvar.Get("GITINCOGNITO_HOME")
	for _, name := range []string{"pre-commit", "pre-push"} {
		if err := installHook(env.Dir, name, bin, home); err != nil {
			return env, err
		}
	}
	return env, nil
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
