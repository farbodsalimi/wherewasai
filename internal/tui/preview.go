package tui

import (
	"strings"

	"charm.land/bubbles/v2/viewport"
	"charm.land/glamour/v2"
	"charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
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

// syncPreview sizes the viewport to the preview pane and loads the current
// preview content, rendered as markdown.
func (m *Model) syncPreview() {
	width, height := m.previewSize()
	m.viewport.SetWidth(width)
	m.viewport.SetHeight(height)

	var content string
	switch {
	case m.previewLoading:
		content = dimStyle.Render("Loading preview...")
	case m.previewText == "":
		content = dimStyle.Render("No preview available")
	default:
		content = m.renderMarkdown(m.previewID, m.previewText, width)
	}
	content = m.renderMatches(width) + content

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
	style := styles.DarkStyle
	if m.lightBackground {
		style = styles.LightStyle
	}
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle(style),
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
	return padLines(strings.Split(m.viewport.View(), "\n"), width, height)
}
