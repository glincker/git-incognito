package cli

import (
	"errors"
	"fmt"
	"strings"
)

// hookSnippets call the same guard commands the installed git hooks call.
// The pre-push shell reads the ref lines git feeds on stdin.
var hookSnippets = map[string]string{
	"lefthook": `# lefthook.yml
pre-commit:
  commands:
    incognito-guard:
      run: git-incognito guard check --staged
pre-push:
  commands:
    incognito-guard:
      use_stdin: true
      run: |
        while read -r lref lsha rref rsha; do
          case "$lsha" in ''|0000000000000000000000000000000000000000) continue ;; esac
          git-incognito guard check --range "$rsha..$lsha" || exit $?
        done
`,
	"husky": `# .husky/pre-commit
git-incognito guard check --staged

# .husky/pre-push
while read -r lref lsha rref rsha; do
  case "$lsha" in ''|0000000000000000000000000000000000000000) continue ;; esac
  git-incognito guard check --range "$rsha..$lsha" || exit $?
done
`,
	"pre-commit": `# .pre-commit-config.yaml
repos:
  - repo: local
    hooks:
      - id: incognito-guard
        name: git-incognito guard (staged)
        entry: git-incognito guard check --staged
        language: system
        pass_filenames: false
        always_run: true
        stages: [pre-commit]
      - id: incognito-guard-push
        name: git-incognito guard (push range)
        entry: sh -c 'test -z "$PRE_COMMIT_TO_REF" || git-incognito guard check --range "$PRE_COMMIT_FROM_REF..$PRE_COMMIT_TO_REF"'
        language: system
        pass_filenames: false
        always_run: true
        stages: [pre-push]
`,
}

func hooksSnippet(c *Ctx, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: git incognito hooks snippet <lefthook|husky|pre-commit>")
	}
	s, ok := hookSnippets[args[0]]
	if !ok {
		return fmt.Errorf("unknown hook manager %q, want lefthook, husky or pre-commit", args[0])
	}
	c.Emit(map[string]any{"ok": true, "manager": args[0], "snippet": s}, strings.TrimRight(s, "\n"))
	return nil
}
