package tui

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func typed(text string) tea.KeyPressMsg {
	return tea.KeyPressMsg(tea.Key{Text: text, Code: tea.KeyExtended})
}

func specialKey(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg(tea.Key{Code: code})
}

// press sends each message to model in turn and returns the last command.
func press(t *testing.T, model Model, msgs ...tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	var command tea.Cmd
	for _, msg := range msgs {
		var updated tea.Model
		updated, command = model.Update(msg)
		model = updated.(Model)
	}
	return model, command
}

func TestModelFilters(t *testing.T) {
	items := []Item{
		{ID: "a", Prompt: "fix parser"},
		{ID: "b", Prompt: "add parser tests"},
		{ID: "a", Prompt: "parser still broken"},
		{ID: "c", Prompt: "add authentication"},
	}

	tests := []struct {
		name     string
		query    string
		wantIDs  []string
		wantHits []int
	}{
		{name: "groups prompts by session", query: "parser", wantIDs: []string{"a", "b"}, wantHits: []int{2, 1}},
		{name: "single match", query: "auth", wantIDs: []string{"c"}, wantHits: []int{1}},
		{name: "no match", query: "zzz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, _ := press(t, newModel(items, nil), typed(tt.query))

			var ids []string
			var hits []int
			for _, group := range model.groups {
				ids = append(ids, group.id)
				hits = append(hits, len(group.hits))
			}
			assert.Equal(t, tt.wantIDs, ids)
			assert.Equal(t, tt.wantHits, hits)
			assert.Equal(t, 3, model.sessionCount, "session count covers every session")
		})
	}
}

func TestModelSelects(t *testing.T) {
	items := []Item{{ID: "new", Prompt: "add authentication"}, {ID: "old", Prompt: "fix parser"}}

	tests := []struct {
		name     string
		keys     []tea.Msg
		wantID   string
		wantQuit bool
	}{
		{name: "enter selects first row", keys: []tea.Msg{specialKey(tea.KeyEnter)}, wantID: "new", wantQuit: true},
		{
			name:     "enter selects filtered row",
			keys:     []tea.Msg{typed("parser"), specialKey(tea.KeyEnter)},
			wantID:   "old",
			wantQuit: true,
		},
		{
			name:     "enter with no match selects nothing",
			keys:     []tea.Msg{typed("zzz"), specialKey(tea.KeyEnter)},
			wantQuit: true,
		},
		{name: "escape quits without selecting", keys: []tea.Msg{specialKey(tea.KeyEscape)}, wantQuit: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, command := press(t, newModel(items, nil), tt.keys...)
			assert.Equal(t, tt.wantID, model.selectedID)
			if tt.wantQuit {
				require.NotNil(t, command)
				assert.IsType(t, tea.QuitMsg{}, command())
			}
		})
	}
}

func TestModelNavigation(t *testing.T) {
	tests := []struct {
		name       string
		keys       []tea.Msg
		wantCursor int
	}{
		{name: "down", keys: []tea.Msg{specialKey(tea.KeyDown)}, wantCursor: 1},
		{name: "down then up", keys: []tea.Msg{specialKey(tea.KeyDown), specialKey(tea.KeyUp)}, wantCursor: 0},
		{name: "up clamps at top", keys: []tea.Msg{specialKey(tea.KeyUp)}, wantCursor: 0},
		{
			name:       "page down clamps at bottom",
			keys:       []tea.Msg{specialKey(tea.KeyDown), specialKey(tea.KeyPgDown)},
			wantCursor: 2,
		},
		{
			name:       "page up returns to top",
			keys:       []tea.Msg{specialKey(tea.KeyPgDown), specialKey(tea.KeyPgUp)},
			wantCursor: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := newModel([]Item{{ID: "one"}, {ID: "two"}, {ID: "three"}}, nil)
			model.height = 4

			model, _ = press(t, model, tt.keys...)
			assert.Equal(t, tt.wantCursor, model.cursor)
		})
	}
}

func TestModelCachesPreview(t *testing.T) {
	tests := []struct {
		name        string
		secondID    string
		wantCommand bool
	}{
		{name: "same session reuses the cached preview", secondID: "first"},
		{name: "other session loads its preview", secondID: "second", wantCommand: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			model := newModel([]Item{
				{ID: "first", Prompt: "first prompt"},
				{ID: tt.secondID, Prompt: "second prompt"},
			}, func(id string) (string, error) {
				calls++
				return "preview for " + id, nil
			})

			model, _ = press(t, model, model.loadSelectedPreview()())
			assert.Equal(t, 1, calls)

			model, command := press(t, model, specialKey(tea.KeyDown))
			if !tt.wantCommand {
				assert.Nil(t, command, "cached preview triggered another command")
				assert.Equal(t, "preview for first", model.previewText)
				return
			}
			assert.NotNil(t, command, "uncached preview did not trigger a load")
		})
	}
}

func TestModelTogglesFocus(t *testing.T) {
	tests := []struct {
		name            string
		width           int
		tabs            int
		wantNarrow      bool
		wantFocusedWide bool
	}{
		{name: "narrow tab shows preview", width: narrowWidth - 1, tabs: 1, wantNarrow: true},
		{name: "narrow tab twice shows sessions", width: narrowWidth - 1, tabs: 2},
		{name: "wide tab focuses preview", width: narrowWidth, tabs: 1, wantFocusedWide: true},
		{name: "wide tab twice focuses sessions", width: narrowWidth, tabs: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := newModel([]Item{{ID: "one"}}, nil)
			model.width = tt.width

			keys := make([]tea.Msg, tt.tabs)
			for i := range keys {
				keys[i] = specialKey(tea.KeyTab)
			}
			model, _ = press(t, model, keys...)
			assert.Equal(t, tt.wantNarrow, model.previewOnNarrow)
			assert.Equal(t, tt.wantFocusedWide, model.previewFocused)
		})
	}
}

func TestModelScrollsFocusedPreview(t *testing.T) {
	newScrollable := func(t *testing.T) (Model, int) {
		model := newModel([]Item{{ID: "one"}}, nil)
		model.previewID = "one"
		model.previewText = strings.Repeat("line\n\n", 20)
		model.previewFocused = true
		model, _ = press(t, model, tea.WindowSizeMsg{Width: 120, Height: 12})
		total, visible := model.viewport.TotalLineCount(), model.viewport.Height()
		require.Greater(t, total, visible, "preview should be scrollable")
		return model, total - visible
	}
	repeat := func(code rune, n int) []tea.Msg {
		keys := make([]tea.Msg, n)
		for i := range keys {
			keys[i] = specialKey(code)
		}
		return keys
	}

	tests := []struct {
		name string
		keys []tea.Msg
		// want returns the expected offset given the largest one.
		want func(maxOffset int) int
	}{
		{name: "down scrolls one line", keys: repeat(tea.KeyDown, 1), want: func(int) int { return 1 }},
		{
			name: "page down clamps at bottom",
			keys: repeat(tea.KeyPgDown, 10),
			want: func(maxOffset int) int { return maxOffset },
		},
		{
			name: "page up clamps at top",
			keys: append(repeat(tea.KeyPgDown, 10), repeat(tea.KeyPgUp, 10)...),
			want: func(int) int { return 0 },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, maxOffset := newScrollable(t)
			model, _ = press(t, model, tt.keys...)
			assert.Equal(t, tt.want(maxOffset), model.viewport.YOffset())
		})
	}
}

func TestModelFollowsTerminalBackground(t *testing.T) {
	tests := []struct {
		name      string
		color     color.Color
		wantLight bool
	}{
		{name: "light background uses the light style", color: color.White, wantLight: true},
		{name: "dark background keeps the dark style", color: color.Black},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := newModel(nil, nil)
			dark := model.renderMarkdown("abc", "# Title", 40)

			updated, _ := model.Update(tea.BackgroundColorMsg{Color: tt.color})
			model = updated.(Model)
			got := model.renderMarkdown("abc", "# Title", 40)

			assert.Equal(t, tt.wantLight, model.lightBackground)
			if tt.wantLight {
				assert.NotEqual(t, dark, got, "a light background should re-render with the light style")
				return
			}
			assert.Equal(t, dark, got)
		})
	}
}
