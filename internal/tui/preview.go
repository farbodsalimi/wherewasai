package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/viewport"
	"charm.land/glamour/v2"
	"charm.land/lipgloss/v2"
)

var (
	previewTitleStyle = func() lipgloss.Style {
		border := lipgloss.RoundedBorder()
		border.Right = "├"
		return lipgloss.NewStyle().BorderStyle(border).Padding(0, 1)
	}()

	previewInfoStyle = func() lipgloss.Style {
		border := lipgloss.RoundedBorder()
		border.Left = "┤"
		return previewTitleStyle.BorderStyle(border)
	}()
)

// renderKey identifies a rendered preview: the same session renders
// differently at different widths.
type renderKey struct {
	id    string
	width int
}

func newPreviewViewport() viewport.Model {
	vp := viewport.New()
	vp.MouseWheelEnabled = true
	return vp
}

// previewChromeHeight is the number of lines the preview header and footer
// take around the viewport.
func previewChromeHeight() int {
	return lipgloss.Height(previewTitleStyle.Render("x")) + lipgloss.Height(previewInfoStyle.Render("x"))
}

// syncPreview sizes the viewport to the preview pane and loads the current
// preview content, rendered as markdown.
func (m *Model) syncPreview() {
	width, height := m.previewSize()
	m.viewport.SetWidth(width)
	m.viewport.SetHeight(max(1, height-previewChromeHeight()))

	var content string
	switch {
	case m.previewLoading:
		content = dimStyle.Render("Loading preview...")
	case m.previewText == "":
		content = dimStyle.Render("No preview available")
	default:
		content = m.renderMarkdown(m.previewID, m.previewText, width)
	}

	if content == m.previewContent {
		return
	}
	m.previewContent = content
	m.viewport.SetContent(content)
	if m.previewShownID != m.previewID {
		m.previewShownID = m.previewID
		m.viewport.GotoTop()
	}
}

func (m *Model) renderMarkdown(id, text string, width int) string {
	key := renderKey{id: id, width: width}
	if rendered, ok := m.rendered[key]; ok {
		return rendered
	}

	text = normalizePreview(text)
	rendered := lipgloss.Wrap(text, max(1, width), "")
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(max(1, width-4)),
	)
	if err == nil {
		if output, err := renderer.Render(text); err == nil {
			rendered = strings.Trim(output, "\n")
		}
	}
	m.rendered[key] = rendered
	return rendered
}

func (m Model) renderPreview(width, height int) string {
	borderColor := lipgloss.Color("240")
	if m.previewActive() {
		borderColor = lipgloss.Color("63")
	}

	title := previewTitleStyle.BorderForeground(borderColor).Render("Preview")
	header := lipgloss.JoinHorizontal(lipgloss.Center, title,
		lipgloss.NewStyle().Foreground(borderColor).Render(
			strings.Repeat("─", max(0, width-lipgloss.Width(title)))))

	info := previewInfoStyle.BorderForeground(borderColor).Render(
		fmt.Sprintf("%3.f%%", m.viewport.ScrollPercent()*100))
	footer := lipgloss.JoinHorizontal(lipgloss.Center,
		lipgloss.NewStyle().Foreground(borderColor).Render(
			strings.Repeat("─", max(0, width-lipgloss.Width(info)))),
		info)

	body := padLines(strings.Split(m.viewport.View(), "\n"), width, m.viewport.Height())
	return padLines(strings.Split(lipgloss.JoinVertical(lipgloss.Left, header, body, footer), "\n"), width, height)
}
