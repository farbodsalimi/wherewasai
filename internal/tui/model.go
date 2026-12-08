package tui

import (
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/farbodsalimi/wherewasai/internal/search"
)

const narrowWidth = 100

type previewMsg struct {
	id   string
	text string
	err  error
}

type Model struct {
	items           []Item
	candidates      []string
	results         []search.Result
	query           string
	cursor          int
	offset          int
	width           int
	height          int
	preview         PreviewFunc
	previews        map[string]string
	previewText     string
	previewID       string
	previewLoading  bool
	previewFocused  bool
	previewOnNarrow bool
	previewContent  string
	previewShownID  string
	rendered        map[renderKey]string
	viewport        viewport.Model
	selectedID      string
}

func newModel(items []Item, preview PreviewFunc) Model {
	candidates := make([]string, len(items))
	for i, item := range items {
		candidates[i] = item.Prompt
	}
	return Model{
		items:      items,
		candidates: candidates,
		results:    search.Find("", candidates),
		preview:    preview,
		previews:   make(map[string]string),
		rendered:   make(map[renderKey]string),
		viewport:   newPreviewViewport(),
	}
}

func (m Model) Init() tea.Cmd {
	return m.loadSelectedPreview()
}

func (m Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ensureVisible()
		m.syncPreview()
		return m, nil

	case tea.MouseWheelMsg:
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd

	case previewMsg:
		text := msg.text
		if msg.err != nil {
			text = "Preview unavailable: " + msg.err.Error()
		}
		m.previews[msg.id] = text
		if item, ok := m.selectedItem(); ok && item.ID == msg.id {
			m.previewID = msg.id
			m.previewText = text
			m.previewLoading = false
			m.syncPreview()
		}
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "esc":
		return m, tea.Quit
	case "enter":
		if item, ok := m.selectedItem(); ok {
			m.selectedID = item.ID
		}
		return m, tea.Quit
	case "up", "ctrl+p":
		if m.previewActive() {
			return m.scrollPreview(-1)
		}
		return m.move(-1)
	case "down", "ctrl+n":
		if m.previewActive() {
			return m.scrollPreview(1)
		}
		return m.move(1)
	case "pgup":
		if m.previewActive() {
			return m.scrollPreview(-m.pageSize())
		}
		return m.move(-m.pageSize())
	case "pgdown":
		if m.previewActive() {
			return m.scrollPreview(m.pageSize())
		}
		return m.move(m.pageSize())
	case "tab":
		if m.width < narrowWidth {
			m.previewOnNarrow = !m.previewOnNarrow
		} else {
			m.previewFocused = !m.previewFocused
		}
		return m, nil
	case "ctrl+u":
		return m.setQuery("")
	case "backspace", "delete":
		runes := []rune(m.query)
		if len(runes) > 0 {
			return m.setQuery(string(runes[:len(runes)-1]))
		}
		return m, nil
	}

	if text := msg.Key().Text; text != "" {
		return m.setQuery(m.query + text)
	}
	return m, nil
}

func (m Model) setQuery(query string) (tea.Model, tea.Cmd) {
	m.query = query
	m.results = search.Find(query, m.candidates)
	m.cursor = 0
	m.offset = 0
	return m, m.loadSelectedPreview()
}

func (m Model) move(delta int) (tea.Model, tea.Cmd) {
	if len(m.results) == 0 {
		return m, nil
	}
	m.cursor = max(0, min(m.cursor+delta, len(m.results)-1))
	m.ensureVisible()
	return m, m.loadSelectedPreview()
}

func (m Model) scrollPreview(delta int) (tea.Model, tea.Cmd) {
	if delta < 0 {
		m.viewport.ScrollUp(-delta)
	} else {
		m.viewport.ScrollDown(delta)
	}
	return m, nil
}

func (m Model) previewActive() bool {
	if m.width < narrowWidth {
		return m.previewOnNarrow
	}
	return m.previewFocused
}

func (m Model) previewSize() (int, int) {
	width := m.width
	if width <= 0 {
		width = 100
	}
	if width >= narrowWidth {
		listWidth := max(40, width*2/5)
		width = max(1, width-listWidth-3)
	}
	return width, m.pageSize()
}

func (m *Model) ensureVisible() {
	pageSize := m.pageSize()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+pageSize {
		m.offset = m.cursor - pageSize + 1
	}
	maxOffset := max(0, len(m.results)-pageSize)
	m.offset = min(m.offset, maxOffset)
}

func (m Model) pageSize() int {
	return max(1, m.height-3)
}

func (m Model) selectedItem() (Item, bool) {
	if m.cursor < 0 || m.cursor >= len(m.results) {
		return Item{}, false
	}
	return m.items[m.results[m.cursor].Index], true
}

func (m *Model) loadSelectedPreview() tea.Cmd {
	defer m.syncPreview()

	item, ok := m.selectedItem()
	if !ok || m.preview == nil {
		m.previewID = ""
		m.previewText = ""
		m.previewLoading = false
		return nil
	}
	if item.ID == m.previewID && (m.previewLoading || m.previewText != "") {
		return nil
	}
	if text, ok := m.previews[item.ID]; ok {
		m.previewID = item.ID
		m.previewText = text
		m.previewLoading = false
		return nil
	}

	m.previewID = item.ID
	m.previewText = ""
	m.previewLoading = true
	preview := m.preview
	id := item.ID
	return func() tea.Msg {
		text, err := preview(id)
		return previewMsg{id: id, text: text, err: err}
	}
}

func normalizePreview(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\t", "    "))
}
