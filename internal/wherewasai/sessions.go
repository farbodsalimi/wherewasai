package wherewasai

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/farbodsalimi/wherewasai/internal/session"
)

// allDirs labels sessions loaded from every directory.
const allDirs = "all directories"

// loadSessions returns the current directory and every provider's sessions
// for it, newest first, or every session and allDirs when all is set. A
// provider that fails is reported and skipped.
func loadSessions(all bool) (string, []session.Session, map[string]provider, error) {
	currentDir, err := os.Getwd()
	if err != nil {
		return "", nil, nil, fmt.Errorf("get current directory: %w", err)
	}
	if resolved, resolveErr := filepath.EvalSymlinks(currentDir); resolveErr == nil {
		currentDir = resolved
	}

	var providers []provider
	if all {
		providers, err = allProviders()
	} else {
		providers, err = newProviders(currentDir)
	}
	if err != nil {
		return "", nil, nil, err
	}
	// An empty directory makes providers match every session.
	matchDir := currentDir
	if all {
		currentDir, matchDir = allDirs, ""
	}
	// Providers read separate stores, so load them concurrently.
	found := make([][]session.Session, len(providers))
	errs := make([]error, len(providers))
	var wg sync.WaitGroup
	for i, provider := range providers {
		wg.Go(func() { found[i], errs[i] = provider.load(matchDir) })
	}
	wg.Wait()

	byName := make(map[string]provider, len(providers))
	var sessions []session.Session
	for i, provider := range providers {
		byName[provider.name] = provider
		if errs[i] != nil {
			fmt.Fprintf(os.Stderr, "wherewasai: skipping %s sessions: %v\n", provider.name, errs[i])
			continue
		}
		sessions = append(sessions, found[i]...)
	}
	session.SortNewest(sessions)
	return currentDir, sessions, byName, nil
}
