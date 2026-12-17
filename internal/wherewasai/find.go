package wherewasai

import (
	"bytes"
	"fmt"
	"io"

	"github.com/farbodsalimi/wherewasai/internal/tui"
)

// Find opens the session picker and resumes the selected session.
func Find(output io.Writer) error {
	currentDir, sessions, providers, err := loadSessions(false)
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Fprintf(output, "No sessions found for %s\n", currentDir)
		return nil
	}

	owners := make(map[string]provider, len(sessions))
	items := make([]tui.Item, 0)
	for _, session := range sessions {
		owners[session.ID] = providers[session.Provider]
		// One row per prompt, so matches stay readable and rank by score.
		for _, prompt := range session.Prompts {
			items = append(items, tui.Item{
				ID:     session.ID,
				Source: session.Provider,
				Date:   session.Modified.Format("2006-01-02 15:04"),
				Prompt: prompt,
			})
		}
	}
	id, err := tui.Select(items, func(id string) (string, error) {
		var preview bytes.Buffer
		err := owners[id].preview(&preview, id)
		return preview.String(), err
	})
	if err != nil || id == "" {
		return err
	}
	return owners[id].resume(id)
}
