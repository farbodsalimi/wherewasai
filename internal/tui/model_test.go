package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestModelFiltersAndSelects(t *testing.T) {
	model := newModel([]Item{
		{ID: "new", Prompt: "add authentication"},
		{ID: "old", Prompt: "fix parser"},
	}, nil)

	updated, _ := model.Update(typed("parser"))
	model = updated.(Model)
	if len(model.groups) != 1 || model.groups[0].id != "old" {
		t.Fatalf("filtered groups = %+v", model.groups)
	}

	updated, command := model.Update(specialKey(tea.KeyEnter))
	model = updated.(Model)
	if command == nil {
		t.Fatal("enter did not quit")
	}
	if model.selectedID != "old" {
		t.Fatalf("selected ID = %q, want old", model.selectedID)
	}
}

func TestModelNavigation(t *testing.T) {
	model := newModel([]Item{{ID: "one"}, {ID: "two"}, {ID: "three"}}, nil)
	model.height = 4

	updated, _ := model.Update(specialKey(tea.KeyDown))
	model = updated.(Model)
	if model.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", model.cursor)
	}

	updated, _ = model.Update(specialKey(tea.KeyPgDown))
	model = updated.(Model)
	if model.cursor != 2 {
		t.Fatalf("cursor = %d, want 2", model.cursor)
	}
}

func TestModelCachesPreview(t *testing.T) {
	calls := 0
	model := newModel([]Item{
		{ID: "same", Prompt: "first prompt"},
		{ID: "same", Prompt: "second prompt"},
	}, func(id string) (string, error) {
		calls++
		return "preview for " + id, nil
	})

	command := model.Init()
	updated, _ := model.Update(command())
	model = updated.(Model)
	if calls != 1 {
		t.Fatalf("preview calls = %d, want 1", calls)
	}

	updated, command = model.Update(specialKey(tea.KeyDown))
	model = updated.(Model)
	if command != nil {
		t.Fatal("cached preview triggered another command")
	}
	if model.previewText != "preview for same" {
		t.Fatalf("preview text = %q", model.previewText)
	}
}

func TestModelTogglesNarrowPreview(t *testing.T) {
	model := newModel([]Item{{ID: "one"}}, nil)
	model.width = narrowWidth - 1

	updated, _ := model.Update(specialKey(tea.KeyTab))
	model = updated.(Model)
	if !model.previewOnNarrow {
		t.Fatal("tab did not show narrow preview")
	}
}

func TestModelScrollsFocusedPreview(t *testing.T) {
	model := newModel([]Item{{ID: "one"}}, nil)
	model.previewID = "one"
	model.previewText = strings.Repeat("line\n\n", 20)
	model.previewFocused = true
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 12})
	model = updated.(Model)
	total, visible := model.viewport.TotalLineCount(), model.viewport.Height()
	if total <= visible {
		t.Fatalf("content lines = %d, viewport height = %d; want scrollable", total, visible)
	}

	updated, _ = model.Update(specialKey(tea.KeyDown))
	model = updated.(Model)
	if got := model.viewport.YOffset(); got != 1 {
		t.Fatalf("preview offset = %d, want 1", got)
	}

	for range 10 {
		updated, _ = model.Update(specialKey(tea.KeyPgDown))
		model = updated.(Model)
	}
	if got, want := model.viewport.YOffset(), total-visible; got != want {
		t.Fatalf("preview offset = %d, want clamped value %d", got, want)
	}

	for range 10 {
		updated, _ = model.Update(specialKey(tea.KeyPgUp))
		model = updated.(Model)
	}
	if got := model.viewport.YOffset(); got != 0 {
		t.Fatalf("preview offset = %d, want 0", got)
	}
}

func typed(text string) tea.KeyPressMsg {
	return tea.KeyPressMsg(tea.Key{Text: text, Code: tea.KeyExtended})
}

func specialKey(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg(tea.Key{Code: code})
}

func TestModelGroupsPromptsBySession(t *testing.T) {
	model := newModel([]Item{
		{ID: "a", Prompt: "fix parser"},
		{ID: "b", Prompt: "add parser tests"},
		{ID: "a", Prompt: "parser still broken"},
	}, nil)

	updated, _ := model.Update(typed("parser"))
	model = updated.(Model)
	if len(model.groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(model.groups))
	}
	if got := model.groups[0]; got.id != "a" || len(got.hits) != 2 {
		t.Fatalf("first group = %+v, want session a with 2 hits", got)
	}
	if model.sessionCount != 2 {
		t.Fatalf("session count = %d, want 2", model.sessionCount)
	}
}
