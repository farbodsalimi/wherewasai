package tui

import "github.com/farbodsalimi/wherewasai/internal/search"

// group is one session in the result list, with every prompt in it that
// matched the query.
type group struct {
	id     string
	source string
	date   string
	// hits are the session's matching prompts, best match first.
	hits []search.Result
}

// groupResults folds per-prompt search results into one entry per session.
// Sessions are ordered by their best-ranked prompt.
func groupResults(items []Item, results []search.Result) []group {
	positions := make(map[string]int)
	var groups []group
	for _, result := range results {
		item := items[result.Index]
		position, ok := positions[item.ID]
		if !ok {
			position = len(groups)
			positions[item.ID] = position
			groups = append(groups, group{id: item.ID, source: item.Source, date: item.Date})
		}
		groups[position].hits = append(groups[position].hits, result)
	}
	return groups
}

func countSessions(items []Item) int {
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		seen[item.ID] = struct{}{}
	}
	return len(seen)
}
