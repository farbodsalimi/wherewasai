package search

import (
	"sort"
	"strings"

	"github.com/sahilm/fuzzy"
)

type Result struct {
	Index          int
	Score          int
	MatchedIndexes []int
}

// Find ranks candidates against every whitespace-separated term in query.
// Equal scores retain candidate order, which callers use for recency.
func Find(query string, candidates []string) []Result {
	terms := strings.Fields(query)
	if len(terms) == 0 {
		results := make([]Result, len(candidates))
		for i := range candidates {
			results[i].Index = i
		}
		return results
	}

	scores := make([]int, len(candidates))
	matchedTerms := make([]int, len(candidates))
	matchedBytes := make([][]int, len(candidates))
	for _, term := range terms {
		for _, match := range fuzzy.FindNoSort(term, candidates) {
			scores[match.Index] += match.Score
			matchedTerms[match.Index]++
			matchedBytes[match.Index] = append(matchedBytes[match.Index], match.MatchedIndexes...)
		}
	}

	results := make([]Result, 0, len(candidates))
	for i, count := range matchedTerms {
		if count != len(terms) {
			continue
		}
		results = append(results, Result{
			Index:          i,
			Score:          scores[i],
			MatchedIndexes: runeIndexes(candidates[i], matchedBytes[i]),
		})
	}
	sort.SliceStable(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})
	return results
}

func runeIndexes(value string, byteIndexes []int) []int {
	wanted := make(map[int]struct{}, len(byteIndexes))
	for _, index := range byteIndexes {
		wanted[index] = struct{}{}
	}

	indexes := make([]int, 0, len(wanted))
	runeIndex := 0
	for byteIndex := range value {
		if _, ok := wanted[byteIndex]; ok {
			indexes = append(indexes, runeIndex)
		}
		runeIndex++
	}
	return indexes
}
