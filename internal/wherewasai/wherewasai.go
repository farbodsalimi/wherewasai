package wherewasai

import (
	"bytes"
	"fmt"
	"io"

	"github.com/farbodsalimi/wherewasai/internal/claude"
	"github.com/farbodsalimi/wherewasai/internal/tui"
)

// Run executes the command for the supplied arguments.
func Run(args []string, output io.Writer) error {
	switch {
	case len(args) > 0 && (args[0] == "-f" || args[0] == "--find"):
		return find(output)
	default:
		return list(output)
	}
}

func list(output io.Writer) error {
	currentDir, sessionsDir, err := claude.Locate()
	if err != nil {
		return err
	}
	sessions, err := claude.LoadSessions(sessionsDir)
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Fprintf(output, "No Claude sessions found for %s\n", currentDir)
		return nil
	}

	fmt.Fprintf(output, "Claude sessions for %s\n\n", currentDir)
	fmt.Fprintf(output, "%-36s  %-19s  %s\n", "SESSION ID", "LAST UPDATED", "FIRST PROMPT")
	for _, session := range sessions {
		fmt.Fprintf(output, "%-36s  %-19s  %s\n",
			session.ID,
			session.Modified.Format("2006-01-02 15:04:05"),
			session.Prompt,
		)
	}
	return nil
}

func find(output io.Writer) error {
	currentDir, sessionsDir, err := claude.Locate()
	if err != nil {
		return err
	}
	sessions, err := claude.LoadSessions(sessionsDir)
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Fprintf(output, "No Claude sessions found for %s\n", currentDir)
		return nil
	}

	items := make([]tui.Item, 0)
	for _, session := range sessions {
		// One row per prompt, so matches stay readable and rank by score.
		for _, prompt := range session.Prompts {
			items = append(items, tui.Item{
				ID:     session.ID,
				Date:   session.Modified.Format("2006-01-02 15:04"),
				Prompt: prompt,
			})
		}
	}
	id, err := tui.Select(items, func(id string) (string, error) {
		var preview bytes.Buffer
		err := claude.Preview(&preview, sessionsDir, id)
		return preview.String(), err
	})
	if err != nil || id == "" {
		return err
	}
	return claude.Resume(id)
}
