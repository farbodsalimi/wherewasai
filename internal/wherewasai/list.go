package wherewasai

import (
	"fmt"
	"io"
)

// List prints a table of sessions for the current directory.
func List(output io.Writer) error {
	currentDir, sessions, _, err := loadSessions(false)
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Fprintf(output, "No sessions found for %s\n", currentDir)
		return nil
	}

	fmt.Fprintf(output, "Sessions for %s\n\n", currentDir)
	fmt.Fprintf(output, "%-8s  %-36s  %-19s  %s\n", "PROVIDER", "SESSION ID", "LAST UPDATED", "FIRST PROMPT")
	for _, session := range sessions {
		fmt.Fprintf(output, "%-8s  %-36s  %-19s  %s\n",
			session.Provider,
			session.ID,
			session.Modified.Format("2006-01-02 15:04:05"),
			session.Prompt,
		)
	}
	return nil
}
