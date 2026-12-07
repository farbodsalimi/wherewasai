package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	accentStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("63")).Bold(true)
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	matchStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("212")).Underline(true)
	selectedStyle = lipgloss.NewStyle().Bold(true)
)

func (m Model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.WindowTitle = "wherewasai"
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
	bodyHeight := max(1, height-3)

	header := m.renderHeader(width)
	footer := m.renderFooter(width)
	var body string
	if width < narrowWidth {
		if m.previewOnNarrow {
			body = m.renderPreview(width, bodyHeight)
		} else {
			body = m.renderList(width, bodyHeight)
		}
	} else {
		listWidth := max(40, width*2/5)
		previewWidth := max(1, width-listWidth-3)
		body = lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.renderList(listWidth, bodyHeight),
			dimStyle.Render(" | "),
			m.renderPreview(previewWidth, bodyHeight),
		)
	}
	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderHeader(width int) string {
	query := m.query
	if query == "" {
		query = dimStyle.Render("Search prompts")
	}
	count := fmt.Sprintf("%d/%d", len(m.results), len(m.items))
	prefix := accentStyle.Render("wherewasai") + "  > "
	available := max(1, width-lipgloss.Width(prefix)-len(count)-2)
	line := prefix + truncate(query, available)
	spaces := max(1, width-lipgloss.Width(line)-len(count))
	return line + strings.Repeat(" ", spaces) + dimStyle.Render(count)
}

func (m Model) renderFooter(width int) string {
	help := "up/down navigate  tab focus preview  enter resume  esc cancel"
	if m.previewFocused && width >= narrowWidth {
		help = "up/down scroll preview  tab focus results  enter resume  esc cancel"
	}
	if width < narrowWidth {
		if m.previewOnNarrow {
			help = "up/down scroll preview  tab show results  enter resume  esc cancel"
		} else {
			help = "up/down navigate  tab show preview  enter resume  esc cancel"
		}
	}
	return dimStyle.Render(truncate(help, width))
}

func (m Model) renderList(width, height int) string {
	lines := make([]string, 0, height)
	if len(m.results) == 0 {
		lines = append(lines, dimStyle.Render("No matching prompts"))
	} else {
		end := min(len(m.results), m.offset+height)
		for visibleIndex := m.offset; visibleIndex < end; visibleIndex++ {
			result := m.results[visibleIndex]
			item := m.items[result.Index]
			marker := "  "
			style := lipgloss.NewStyle()
			if visibleIndex == m.cursor {
				marker = accentStyle.Render("> ")
				style = selectedStyle
			}
			dateWidth := min(16, max(0, width/3))
			promptWidth := max(1, width-2-dateWidth-1)
			date := dimStyle.Render(fit(item.Date, dateWidth))
			prompt := highlight(item.Prompt, result.MatchedIndexes, promptWidth)
			lines = append(lines, style.Render(marker+date+" "+prompt))
		}
	}
	return padLines(lines, width, height)
}

func (m Model) renderPreview(width, height int) string {
	lines := m.previewLines(width)
	start := min(m.previewScroll, max(0, len(lines)-height))
	end := min(len(lines), start+height)
	lines = lines[start:end]
	return padLines(lines, width, height)
}

func (m Model) previewLines(width int) []string {
	var text string
	switch {
	case m.previewLoading:
		text = dimStyle.Render("Loading preview...")
	case m.previewText == "":
		text = dimStyle.Render("No preview available")
	default:
		text = normalizePreview(m.previewText)
	}
	return strings.Split(lipgloss.Wrap(text, max(1, width), ""), "\n")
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
