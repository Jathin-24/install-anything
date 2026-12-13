package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

func init() {
	register("completion", "Print a shell completion script (bash, zsh, fish, powershell)", cmdCompletion)
}

func commandNames() []string {
	names := make([]string, 0, len(commands))
	for name := range commands {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func cmdCompletion(_ context.Context, a *App, args []string) error {
	fs := newFlagSet("completion")
	pos, err := parse(fs, args, "ia completion <bash|zsh|fish|powershell>")
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("usage: ia completion <bash|zsh|fish|powershell>")
	}
	names := commandNames()
	words := strings.Join(names, " ")

	switch strings.ToLower(pos[0]) {
	case "bash":
		fmt.Fprintf(a.Out, "# ia shell completion (bash). Add to ~/.bashrc:\n#   source <(ia completion bash)\n")
		fmt.Fprintf(a.Out, "complete -W %q ia\n", words)
	case "zsh":
		fmt.Fprintf(a.Out, "# ia shell completion (zsh). Add to ~/.zshrc:\n#   source <(ia completion zsh)\n")
		fmt.Fprintf(a.Out, "_ia_completion() {\n  local -a commands\n  commands=(%s)\n  _describe 'ia command' commands\n}\n\nif [ -n \"$ZSH_VERSION\" ]; then\n  compdef _ia_completion ia\nfi\n", words)
	case "fish":
		fmt.Fprintf(a.Out, "# ia shell completion (fish). Run:\n#   ia completion fish > ~/.config/fish/completions/ia.fish\n")
		fmt.Fprintf(a.Out, "complete -c ia -f -a %q\n", words)
	case "powershell", "pwsh":
		fmt.Fprintf(a.Out, "# ia shell completion (PowerShell). Add to your profile:\n#   ia completion powershell | Out-String | Invoke-Expression\n")
		fmt.Fprintf(a.Out, "Register-ArgumentCompleter -Native -CommandName ia -ScriptBlock {\n    param($wordToComplete, $commandAst, $cursorPosition)\n    %q -split ' ' | Where-Object { $_ -like \"$wordToComplete*\" } | ForEach-Object {\n        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)\n    }\n}\n", words)
	default:
		return usagef("unknown shell %q; use bash, zsh, fish or powershell", pos[0])
	}
	return nil
}
