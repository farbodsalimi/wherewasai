package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	queryStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Bold(true)

	searchBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("212")).
			Padding(0, 1)
)

// headerHeight is the search box: one line of input inside a border.
const headerHeight = 1 + paneFrame

// headerBrand precedes the search input in the header.
var headerBrand = accentStyle.Render("wherewasai") + dimStyle.Render("  │  ")

func (m Model) renderHeader(width int) string {
	inner := max(1, width-paneFrame-2) // border plus one cell of padding each side
	line := headerBrand + m.input.View()
	count := m.renderCount()
	spaces := max(1, inner-lipgloss.Width(line)-lipgloss.Width(count))
	return searchBoxStyle.Width(width).Render(line + strings.Repeat(" ", spaces) + count)
}

func (m Model) renderCount() string {
	return dimStyle.Render(fmt.Sprintf("%d/%d sessions", len(m.groups), m.sessionCount))
}

// inputWidth is how many cells the query may use before it scrolls,
// leaving room for the brand and the widest session count.
func (m Model) inputWidth() int {
	inner := m.width - paneFrame - 2
	widest := lipgloss.Width(fmt.Sprintf("%d/%d sessions", m.sessionCount, m.sessionCount))
	return max(1, inner-lipgloss.Width(headerBrand)-lipgloss.Width(m.input.Prompt)-widest-2)
}

func newSearchInput() textinput.Model {
	input := textinput.New()
	input.Prompt = "❯ "
	input.Placeholder = "Search prompts"
	input.SetVirtualCursor(false)
	styles := textinput.DefaultDarkStyles()
	styles.Focused.Prompt = accentStyle
	styles.Focused.Text = queryStyle
	styles.Focused.Placeholder = dimStyle
	styles.Cursor.Color = lipgloss.Color("63")
	styles.Cursor.Shape = tea.CursorBar
	input.SetStyles(styles)
	input.Focus()
	return input
}

// searchCursor places the input's terminal cursor inside the header.
func (m Model) searchCursor() *tea.Cursor {
	cursor := m.input.Cursor()
	if cursor != nil {
		// The input sits after the border, padding, and brand.
		cursor.X += 2 + lipgloss.Width(headerBrand)
		cursor.Y++
	}
	return cursor
}
