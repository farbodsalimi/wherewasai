package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	accentStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("63")).Bold(true)
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	matchStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("212")).Underline(true)
	selectedStyle = lipgloss.NewStyle().Bold(true)
	queryStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Bold(true)

	searchBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("212")).
			Padding(0, 1)

	focusedPaneStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("63"))
	blurredPaneStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("238"))
)

// paneFrame is the width and height a pane border adds around its content.
const paneFrame = 2

// headerHeight is the search box: one line of input inside a border.
const headerHeight = 1 + paneFrame

func (m Model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion // mouse wheel scrolls the preview
	view.WindowTitle = "wherewasai"
	if cursor := m.input.Cursor(); cursor != nil {
		// The input sits after the border, padding, and brand in the header.
		cursor.X += 2 + lipgloss.Width(headerBrand)
		cursor.Y++
		view.Cursor = cursor
	}
	return view
}

func (m Model) render() string {
	width, height := m.width, m.height
	if width <= 0 {
		width = 100
	}
	if height <= 0 {
		height = 30
	}
	innerHeight := m.pageSize()
	listWidth, previewWidth := m.paneWidths()

	header := m.renderHeader(width)
	footer := m.renderFooter(width)
	list := pane(m.renderList(listWidth-paneFrame, innerHeight), !m.previewActive())
	preview := pane(m.renderPreview(previewWidth-paneFrame, innerHeight), m.previewActive())

	var body string
	switch {
	case width >= narrowWidth:
		body = lipgloss.JoinHorizontal(lipgloss.Top, list, preview)
	case m.previewOnNarrow:
		body = preview
	default:
		body = list
	}
	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

// pane wraps content in a border that is highlighted when the pane has focus.
func pane(content string, focused bool) string {
	if focused {
		return focusedPaneStyle.Render(content)
	}
	return blurredPaneStyle.Render(content)
}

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

func (m Model) renderFooter(width int) string {
	scroll := dimStyle.Render(fmt.Sprintf("%3.f%%", m.viewport.ScrollPercent()*100))
	m.help.SetWidth(max(1, width-lipgloss.Width(scroll)-1))
	help := m.help.ShortHelpView(m.keys.shortHelp())
	spaces := max(1, width-lipgloss.Width(help)-lipgloss.Width(scroll))
	return help + strings.Repeat(" ", spaces) + scroll
}

func (m Model) renderList(width, height int) string {
	lines := make([]string, 0, height)
	if len(m.groups) == 0 {
		lines = append(lines, dimStyle.Render("No matching sessions"))
	} else {
		end := min(len(m.groups), m.offset+m.visibleRows())
		for index := m.offset; index < end; index++ {
			lines = append(lines, m.renderRow(m.groups[index], index == m.cursor, width)...)
		}
	}
	return padLines(lines, width, height)
}

// rowHeight is the number of lines one session takes in the list: its best
// matching prompt, a description, and a blank separator.
const rowHeight = 3

// renderRow draws one session: the best matching prompt as the title and,
// below it, the date and how many prompts matched.
func (m Model) renderRow(g group, selected bool, width int) []string {
	marker, titleStyle := "  ", lipgloss.NewStyle()
	if selected {
		marker, titleStyle = accentStyle.Render("│ "), selectedStyle
	}
	best := g.hits[0]
	title := highlight(m.items[best.Index].Prompt, best.MatchedIndexes, max(1, width-2))

	noun := "prompt"
	if m.input.Value() != "" {
		noun = "match"
	}
	count := fmt.Sprintf("%d %s", len(g.hits), noun)
	if len(g.hits) != 1 {
		count += plural(noun)
	}
	description := g.date + " · " + count
	if g.source != "" {
		description = g.source + " · " + description
	}
	description = truncate(description, max(1, width-2))

	return []string{
		marker + titleStyle.Render(title),
		marker + dimStyle.Render(description),
		"",
	}
}

func plural(noun string) string {
	if strings.HasSuffix(noun, "h") {
		return "es"
	}
	return "s"
}

// renderMatches lists every prompt in the session that matched the query,
// shown above the transcript in the preview.
func (m Model) renderMatches(width int) string {
	if m.input.Value() == "" || m.cursor < 0 || m.cursor >= len(m.groups) {
		return ""
	}
	hits := m.groups[m.cursor].hits
	lines := []string{accentStyle.Render(fmt.Sprintf("Matches (%d)", len(hits)))}
	for _, hit := range hits {
		lines = append(lines, "• "+highlight(m.items[hit.Index].Prompt, hit.MatchedIndexes, max(1, width-2)))
	}
	return strings.Join(lines, "\n") + "\n" + dimStyle.Render(strings.Repeat("─", width)) + "\n"
}

func highlight(value string, indexes []int, width int) string {
	matched := make(map[int]struct{}, len(indexes))
	for _, index := range indexes {
		matched[index] = struct{}{}
	}

	truncated := lipgloss.Width(value) > width
	contentWidth := width
	if truncated && width >= 3 {
		contentWidth -= 3
	}
	runes := []rune(value)
	var output strings.Builder
	used := 0
	for i, r := range runes {
		cellWidth := lipgloss.Width(string(r))
		if used+cellWidth > contentWidth {
			break
		}
		text := string(r)
		if _, ok := matched[i]; ok {
			text = matchStyle.Render(text)
		}
		output.WriteString(text)
		used += cellWidth
	}
	if truncated && width >= 3 {
		output.WriteString("...")
	}
	return output.String()
}

func truncate(value string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(value) <= width {
		return value
	}
	if width <= 3 {
		return strings.Repeat(".", width)
	}

	runes := []rune(value)
	for len(runes) > 0 && lipgloss.Width(string(runes))+3 > width {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "..."
}

func fit(value string, width int) string {
	value = truncate(value, width)
	return value + strings.Repeat(" ", max(0, width-lipgloss.Width(value)))
}

func padLines(lines []string, width, height int) string {
	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	lines = slices.Clone(lines)
	for i, line := range lines {
		lines[i] = line + strings.Repeat(" ", max(0, width-lipgloss.Width(line)))
	}
	return strings.Join(lines, "\n")
}
