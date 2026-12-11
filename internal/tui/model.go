package tui

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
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
	groups          []group
	sessionCount    int
	input           textinput.Model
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
	lightBackground bool
	viewport        viewport.Model
	keys            keyMap
	help            help.Model
	selectedID      string
}

func newModel(items []Item, preview PreviewFunc) Model {
	candidates := make([]string, len(items))
	for i, item := range items {
		candidates[i] = item.Prompt
	}
	return Model{
		items:        items,
		candidates:   candidates,
		groups:       groupResults(items, search.Find("", candidates)),
		sessionCount: countSessions(items),
		preview:      preview,
		previews:     make(map[string]string),
		rendered:     make(map[renderKey]string),
		viewport:     newPreviewViewport(),
		keys:         newKeyMap(),
		help:         help.New(),
		input:        newSearchInput(),
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.loadSelectedPreview(), tea.RequestBackgroundColor)
}

func (m Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.SetWidth(m.inputWidth())
		m.ensureVisible()
		m.syncPreview()
		m.updateKeyHelp()
		return m, nil

	case tea.BackgroundColorMsg:
		if light := !msg.IsDark(); light != m.lightBackground {
			m.lightBackground = light
			m.rendered = make(map[renderKey]string)
			m.syncPreview()
		}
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
	switch {
	case key.Matches(msg, m.keys.quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.resume):
		if item, ok := m.selectedItem(); ok {
			m.selectedID = item.ID
		}
		return m, tea.Quit
	case key.Matches(msg, m.keys.up):
		return m.scroll(-1)
	case key.Matches(msg, m.keys.down):
		return m.scroll(1)
	case key.Matches(msg, m.keys.pageUp):
		return m.page(-1)
	case key.Matches(msg, m.keys.pageDown):
		return m.page(1)
	case key.Matches(msg, m.keys.focus):
		if m.width < narrowWidth {
			m.previewOnNarrow = !m.previewOnNarrow
		} else {
			m.previewFocused = !m.previewFocused
		}
		m.updateKeyHelp()
		return m, nil
	case key.Matches(msg, m.keys.clear):
		m.input.Reset()
		return m.search(nil)
	}

	query := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() == query {
		return m, cmd
	}
	return m.search(cmd)
}

// search reruns the query and selects the best match.
func (m Model) search(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	m.groups = groupResults(m.items, search.Find(m.input.Value(), m.candidates))
	m.cursor = 0
	m.offset = 0
	return m, tea.Batch(cmd, m.loadSelectedPreview())
}

func (m Model) move(delta int) (tea.Model, tea.Cmd) {
	if len(m.groups) == 0 {
		return m, nil
	}
	m.cursor = max(0, min(m.cursor+delta, len(m.groups)-1))
	m.ensureVisible()
	return m, m.loadSelectedPreview()
}

// scroll moves the focused pane: the session list or the preview.
func (m Model) scroll(delta int) (tea.Model, tea.Cmd) {
	if m.previewActive() {
		return m.scrollPreview(delta)
	}
	return m.move(delta)
}

// page moves the focused pane by one screen.
func (m Model) page(direction int) (tea.Model, tea.Cmd) {
	if m.previewActive() {
		return m.scrollPreview(direction * m.pageSize())
	}
	return m.move(direction * m.visibleRows())
}

// updateKeyHelp describes what tab does from the focused pane.
func (m *Model) updateKeyHelp() {
	label := "focus preview"
	if m.previewActive() {
		label = "focus sessions"
	}
	m.keys.focus.SetHelp("tab", label)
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

// paneWidths returns the outer widths of the session list and preview panes.
// Below narrowWidth only one pane is shown, using the full width.
func (m Model) paneWidths() (int, int) {
	width := m.width
	if width <= 0 {
		width = 100
	}
	if width < narrowWidth {
		return width, width
	}
	listWidth := max(40, width*2/5)
	return listWidth, max(paneFrame+1, width-listWidth)
}

// previewSize returns the inner size of the preview pane.
func (m Model) previewSize() (int, int) {
	_, width := m.paneWidths()
	return max(1, width-paneFrame), m.pageSize()
}

func (m *Model) ensureVisible() {
	pageSize := m.visibleRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+pageSize {
		m.offset = m.cursor - pageSize + 1
	}
	maxOffset := max(0, len(m.groups)-pageSize)
	m.offset = min(m.offset, maxOffset)
}

// pageSize is the inner height of a pane: the window minus the header,
// footer, and pane borders.
func (m Model) pageSize() int {
	height := m.height
	if height <= 0 {
		height = 30
	}
	return max(1, height-headerHeight-1-paneFrame)
}

// visibleRows is how many sessions fit in the list pane.
func (m Model) visibleRows() int {
	return max(1, (m.pageSize()+1)/rowHeight)
}

func (m Model) selectedItem() (Item, bool) {
	if m.cursor < 0 || m.cursor >= len(m.groups) {
		return Item{}, false
	}
	return m.items[m.groups[m.cursor].hits[0].Index], true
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
