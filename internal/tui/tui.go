package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
)

type Item struct {
	ID     string
	Source string
	Date   string
	Prompt string
}

type PreviewFunc func(id string) (string, error)

// Select opens the session picker and returns the selected session ID.
func Select(items []Item, preview PreviewFunc) (string, error) {
	final, err := tea.NewProgram(newModel(items, preview)).Run()
	if err != nil {
		return "", fmt.Errorf("run picker: %w", err)
	}
	model, ok := final.(Model)
	if !ok {
		return "", fmt.Errorf("run picker: unexpected model %T", final)
	}
	return model.selectedID, nil
}
