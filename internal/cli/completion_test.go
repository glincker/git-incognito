package cli_test

import (
	"strings"
	"testing"
)

func TestCompletionScripts(t *testing.T) {
	for shell, marker := range map[string]string{
		"bash": "complete -F _git_incognito git-incognito", "zsh": "compdef _git_incognito git-incognito",
		"fish": "complete -c git-incognito", "powershell": "Register-ArgumentCompleter",
	} {
		code, out := run(t, t.TempDir(), "completion", shell)
		if code != 0 || !strings.Contains(out, marker) || !strings.Contains(out, "guard") || !strings.Contains(out, "completion") {
			t.Fatalf("%s: code %d out %q", shell, code, out)
		}
	}
	if code, _ := run(t, t.TempDir(), "completion", "tcsh"); code == 0 {
		t.Fatal("unknown shell must fail")
	}
	if code, _ := run(t, t.TempDir(), "completion"); code == 0 {
		t.Fatal("missing shell must fail")
	}
}
