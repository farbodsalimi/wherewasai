package session

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestSummary(t *testing.T) {
	longPrompt := strings.Repeat("1234567890", 8) + "extra"

	tests := []struct {
		name   string
		prompt string
		want   string
	}{
		{name: "short prompt", prompt: "fix bug", want: "fix bug"},
		{name: "collapses whitespace", prompt: " fix\n\tbug ", want: "fix bug"},
		{name: "truncates long prompt", prompt: longPrompt, want: longPrompt[:77] + "..."},
		{name: "counts runes", prompt: strings.Repeat("你", 81), want: strings.Repeat("你", 77) + "..."},
		{name: "blank prompt", prompt: " \n\t ", want: "(no prompt)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, Summary(tt.prompt))
		})
	}
}

func TestNew(t *testing.T) {
	modified := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		prompts []string
		want    Session
	}{
		{
			name:    "collapses whitespace and drops empty prompts",
			prompts: []string{" ", "a\n b", "c"},
			want:    Session{Provider: "p", ID: "id", Modified: modified, Prompt: "a b", Prompts: []string{"a b", "c"}},
		},
		{
			name: "no prompts",
			want: Session{Provider: "p", ID: "id", Modified: modified, Prompt: "(no prompt)"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, New("p", "id", modified, tt.prompts))
		})
	}
}

func TestSortNewest(t *testing.T) {
	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := older.Add(time.Hour)

	tests := []struct {
		name     string
		sessions []Session
		want     []string
	}{
		{
			name:     "newest first, ties by ID",
			sessions: []Session{{ID: "b", Modified: older}, {ID: "c", Modified: newer}, {ID: "a", Modified: older}},
			want:     []string{"c", "a", "b"},
		},
		{
			name: "no sessions",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			SortNewest(tt.sessions)

			var ids []string
			for _, s := range tt.sessions {
				ids = append(ids, s.ID)
			}
			assert.Equal(t, tt.want, ids)
		})
	}
}
