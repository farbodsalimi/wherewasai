package search

import (
	"slices"
	"testing"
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := Find(tt.query, tt.candidates)
			got := make([]int, len(results))
			for i, result := range results {
				got[i] = result.Index
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("Find() indexes = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFindReturnsRuneIndexes(t *testing.T) {
	results := Find("a", []string{"你a"})
	if len(results) != 1 {
		t.Fatalf("Find() returned %d results, want 1", len(results))
	}
	if got, want := results[0].MatchedIndexes, []int{1}; !slices.Equal(got, want) {
		t.Fatalf("Find() matched indexes = %v, want %v", got, want)
	}
}
