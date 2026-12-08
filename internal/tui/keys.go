package tui

import "charm.land/bubbles/v2/key"

type keyMap struct {
	up, down, pageUp, pageDown key.Binding
	focus, clear, resume, quit key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		up:       key.NewBinding(key.WithKeys("up", "ctrl+p"), key.WithHelp("↑", "up")),
		down:     key.NewBinding(key.WithKeys("down", "ctrl+n"), key.WithHelp("↓", "down")),
		pageUp:   key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup", "page up")),
		pageDown: key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgdn", "page down")),
		focus:    key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "focus preview")),
		clear:    key.NewBinding(key.WithKeys("ctrl+u"), key.WithHelp("ctrl+u", "clear")),
		resume:   key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "resume")),
		quit:     key.NewBinding(key.WithKeys("esc", "ctrl+c"), key.WithHelp("esc", "quit")),
	}
}

func (k keyMap) shortHelp() []key.Binding {
	return []key.Binding{k.up, k.down, k.focus, k.resume, k.quit}
}
