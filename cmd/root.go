package cmd

import (
	"github.com/spf13/cobra"

	"github.com/farbodsalimi/wherewasai/internal/wherewasai"
)

func NewRootCommand() *cobra.Command {
	var list bool

	rootCmd := &cobra.Command{
		Use:   "wherewasai",
		Short: "Find and resume AI coding sessions for the current directory",
		Long: `
          _                                           _
         | |                                         (_)
__      _| |__   ___ _ __ _____      ____ _ ___  __ _ _
\ \ /\ / / '_ \ / _ \ '__/ _ \ \ /\ / / _  / __|/ _  | |
 \ V  V /| | | |  __/ | |  __/\ V  V / (_| \__ \ (_| | |
  \_/\_/ |_| |_|\___|_|  \___| \_/\_/ \__,_|___/\__,_|_|


wherewasai lists the AI coding sessions started in the current directory,
newest first, and resumes the one you pick.

Supported providers:
  claude    Claude Code sessions in $CLAUDE_CONFIG_DIR/projects (default ~/.claude)
  opencode  OpenCode sessions in $XDG_DATA_HOME/opencode/opencode.db
            (default ~/.local/share)
  pi        pi sessions in $PI_CODING_AGENT_DIR/sessions (default ~/.pi/agent)

Without flags it opens a fuzzy picker over every prompt you typed; selecting
a session replaces wherewasai with the provider's CLI (claude --resume <id>,
opencode --session <id>, or pi --session <id>). With --list it prints a table
of sessions instead.

Picker keys:
  type            filter; every space-separated term must match
  ↑/↓, ctrl+p/n   move between sessions
  pgup/pgdn       page through results
  tab             switch focus between results and preview
  ctrl+u          clear the query
  enter           resume the selected session
  esc, ctrl+c     quit without resuming`,
		Example: `  # Search your prompts and resume a session
  wherewasai

  # List sessions for the current directory
  wherewasai --list

  # Back up sessions for the current directory to a zip file
  wherewasai backup`,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if list {
				return wherewasai.List(cmd.OutOrStdout())
			}
			return wherewasai.Find(cmd.OutOrStdout())
		},
	}

	rootCmd.Flags().BoolVarP(&list, "list", "l", false, "print the sessions instead of opening the picker")
	rootCmd.AddCommand(newBackupCommand())

	return rootCmd
}

func Execute(version string) error {
	rootCmd := NewRootCommand()
	rootCmd.Version = version

	rootCmd.CompletionOptions.DisableDefaultCmd = true

	return rootCmd.Execute()
}
