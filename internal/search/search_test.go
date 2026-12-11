package search

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFind(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		candidates []string
		want       []int
	}{
		{
			name:       "empty query preserves order",
			candidates: []string{"newest", "oldest"},
			want:       []int{0, 1},
		},
		{
			name:       "adjacent match ranks first",
			query:      "abc",
			candidates: []string{"axbyc", "abc", "alphabet"},
			want:       []int{1, 0},
		},
		{
			name:       "all terms must match",
			query:      "fix auth",
			candidates: []string{"fix authentication", "fix parser", "authentication bug fix"},
			want:       []int{0, 2},
		},
		{
			name:       "matching ignores case",
			query:      "readme",
			candidates: []string{"Update README", "write tests"},
			want:       []int{0},
		},
		{
			name:       "equal scores preserve source order",
			query:      "same",
			candidates: []string{"same", "same"},
			want:       []int{0, 1},
		},
		{
			name:       "no match",
			query:      "zzz",
			candidates: []string{"abc"},
			want:       []int{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := Find(tt.query, tt.candidates)
			got := make([]int, len(results))
			for i, result := range results {
				got[i] = result.Index
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFindMatchedIndexes(t *testing.T) {
	tests := []struct {
		name      string
		query     string
		candidate string
		want      []int
	}{
		{name: "ascii", query: "ac", candidate: "abc", want: []int{0, 2}},
		{name: "indexes are runes, not bytes", query: "a", candidate: "你a", want: []int{1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := Find(tt.query, []string{tt.candidate})
			if assert.Len(t, results, 1) {
				assert.Equal(t, tt.want, results[0].MatchedIndexes)
			}
		})
	}
}
