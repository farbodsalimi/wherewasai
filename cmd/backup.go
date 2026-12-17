package cmd

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/farbodsalimi/wherewasai/internal/wherewasai"
)

func newBackupCommand() *cobra.Command {
	var output string
	var all bool

	backupCmd := &cobra.Command{
		Use:   "backup",
		Short: "Save sessions to a zip file",
		Long: `Save the AI coding sessions for the current directory to a zip file.

Each session is stored as <provider>/<id>.jsonl, next to a manifest.json that
lists every session's provider, ID, last-updated time, and first prompt.
Claude Code, pi, and Codex transcripts are copied as is; OpenCode sessions are
exported from its database as JSON lines. An existing file is never
overwritten.`,
		Example: `  # Back up sessions for the current directory
  wherewasai backup

  # Back up every session from every directory
  wherewasai backup --all -o ~/ai-sessions.zip`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if output == "" {
				output = "wherewasai-backup-" + time.Now().Format("20060102-150405") + ".zip"
			}
			return wherewasai.Backup(cmd.OutOrStdout(), output, all)
		},
	}

	backupCmd.Flags().StringVarP(&output, "output", "o", "", "zip file to create (default wherewasai-backup-<time>.zip)")
	backupCmd.Flags().BoolVarP(&all, "all", "a", false, "back up sessions from every directory")

	return backupCmd
}
