// Package session holds the provider-neutral session record.
package session

import (
	"sort"
	"strings"
	"time"
)

type Session struct {
	Provider string
	ID       string
	Modified time.Time
	Prompt   string
	Prompts  []string
}

// SortNewest orders sessions newest first, breaking ties by ID.
func SortNewest(sessions []Session) {
	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].Modified.Equal(sessions[j].Modified) {
			return sessions[i].ID < sessions[j].ID
		}
		return sessions[i].Modified.After(sessions[j].Modified)
	})
}

// Summary collapses whitespace and truncates a prompt for table output.
func Summary(prompt string) string {
	prompt = strings.Join(strings.Fields(prompt), " ")
	if prompt == "" {
		return "(no prompt)"
	}

	runes := []rune(prompt)
	if len(runes) > 80 {
		return string(runes[:77]) + "..."
	}
	return prompt
}

// New builds a session from its prompts, collapsing their whitespace and
// dropping empty ones.
func New(provider, id string, modified time.Time, prompts []string) Session {
	var kept []string
	for _, prompt := range prompts {
		if prompt = strings.Join(strings.Fields(prompt), " "); prompt != "" {
			kept = append(kept, prompt)
		}
	}
	first := ""
	if len(kept) > 0 {
		first = kept[0]
	}
	return Session{Provider: provider, ID: id, Modified: modified, Prompt: Summary(first), Prompts: kept}
}
