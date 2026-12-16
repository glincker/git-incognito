package cli

import (
	"fmt"
	"strings"
)

func init() { commands["completion"] = cmdCompletion }

const completionUsage = "usage: git incognito completion <bash|zsh|fish|powershell>"

// cmdCompletion prints a shell completion script for the top level commands.
func cmdCompletion(c *Ctx, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("%s", completionUsage)
	}
	names := strings.Join(CommandNames(), " ")
	var s string
	switch args[0] {
	case "bash":
		s = "_git_incognito() {\n  local cur=\"${COMP_WORDS[COMP_CWORD]}\"\n  if [ \"$COMP_CWORD\" -eq 1 ]; then\n    COMPREPLY=( $(compgen -W \"" + names + "\" -- \"$cur\") )\n  fi\n}\ncomplete -F _git_incognito git-incognito\n"
	case "zsh":
		s = "#compdef git-incognito\n_git_incognito() {\n  local -a cmds\n  cmds=(" + names + ")\n  if (( CURRENT == 2 )); then\n    compadd -a cmds\n  fi\n}\ncompdef _git_incognito git-incognito\n"
	case "fish":
		s = "complete -c git-incognito -f -n '__fish_use_subcommand' -a '" + names + "'\n"
	case "powershell":
		s = "Register-ArgumentCompleter -Native -CommandName git-incognito -ScriptBlock {\n  param($wordToComplete, $commandAst, $cursorPosition)\n  '" + strings.ReplaceAll(names, " ", "','") + "' | Where-Object { $_ -like \"$wordToComplete*\" } | ForEach-Object {\n    [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)\n  }\n}\n"
	default:
		return fmt.Errorf("unknown shell %q. %s", args[0], completionUsage)
	}
	fmt.Fprint(c.Out, s)
	return nil
}
