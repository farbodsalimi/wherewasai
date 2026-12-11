package wherewasai

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/farbodsalimi/wherewasai/internal/claude"
	"github.com/farbodsalimi/wherewasai/internal/codex"
	"github.com/farbodsalimi/wherewasai/internal/opencode"
	"github.com/farbodsalimi/wherewasai/internal/pi"
	"github.com/farbodsalimi/wherewasai/internal/session"
	"github.com/farbodsalimi/wherewasai/internal/tui"
)

// provider reads and resumes one AI coding tool's sessions.
type provider struct {
	name    string
	load    func(currentDir string) ([]session.Session, error)
	preview func(output io.Writer, id string) error
	resume  func(id string) error
}

// List prints a table of sessions for the current directory.
func List(output io.Writer) error {
	currentDir, sessions, _, err := load()
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Fprintf(output, "No sessions found for %s\n", currentDir)
		return nil
	}

	fmt.Fprintf(output, "Sessions for %s\n\n", currentDir)
	fmt.Fprintf(output, "%-8s  %-36s  %-19s  %s\n", "PROVIDER", "SESSION ID", "LAST UPDATED", "FIRST PROMPT")
	for _, session := range sessions {
		fmt.Fprintf(output, "%-8s  %-36s  %-19s  %s\n",
			session.Provider,
			session.ID,
			session.Modified.Format("2006-01-02 15:04:05"),
			session.Prompt,
		)
	}
	return nil
}

// Find opens the session picker and resumes the selected session.
func Find(output io.Writer) error {
	currentDir, sessions, providers, err := load()
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Fprintf(output, "No sessions found for %s\n", currentDir)
		return nil
	}

	owners := make(map[string]provider, len(sessions))
	items := make([]tui.Item, 0)
	for _, session := range sessions {
		owners[session.ID] = providers[session.Provider]
		// One row per prompt, so matches stay readable and rank by score.
		for _, prompt := range session.Prompts {
			items = append(items, tui.Item{
				ID:     session.ID,
				Source: session.Provider,
				Date:   session.Modified.Format("2006-01-02 15:04"),
				Prompt: prompt,
			})
		}
	}
	id, err := tui.Select(items, func(id string) (string, error) {
		var preview bytes.Buffer
		err := owners[id].preview(&preview, id)
		return preview.String(), err
	})
	if err != nil || id == "" {
		return err
	}
	return owners[id].resume(id)
}

// load returns the current directory and every provider's sessions for it,
// newest first. A provider that fails is reported and skipped.
func load() (string, []session.Session, map[string]provider, error) {
	currentDir, err := os.Getwd()
	if err != nil {
		return "", nil, nil, fmt.Errorf("get current directory: %w", err)
	}
	if resolved, resolveErr := filepath.EvalSymlinks(currentDir); resolveErr == nil {
		currentDir = resolved
	}

	providers, err := newProviders(currentDir)
	if err != nil {
		return "", nil, nil, err
	}
	// Providers read separate stores, so load them concurrently.
	found := make([][]session.Session, len(providers))
	errs := make([]error, len(providers))
	var wg sync.WaitGroup
	for i, provider := range providers {
		wg.Go(func() { found[i], errs[i] = provider.load(currentDir) })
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

func newProviders(currentDir string) ([]provider, error) {
	claudeDir, err := claude.Locate(currentDir)
	if err != nil {
		return nil, err
	}
	database, err := opencode.Locate()
	if err != nil {
		return nil, err
	}
	piDir, err := pi.Locate(currentDir)
	if err != nil {
		return nil, err
	}
	codexDatabase, err := codex.Locate()
	if err != nil {
		return nil, err
	}
	return []provider{
		{
			name:    "claude",
			load:    func(dir string) ([]session.Session, error) { return claude.LoadSessions(claudeDir, dir) },
			preview: func(output io.Writer, id string) error { return claude.Preview(output, claudeDir, id) },
			resume:  claude.Resume,
		},
		{
			name:    "opencode",
			load:    func(dir string) ([]session.Session, error) { return opencode.LoadSessions(database, dir) },
			preview: func(output io.Writer, id string) error { return opencode.Preview(output, database, id) },
			resume:  opencode.Resume,
		},
		{
			name:    "pi",
			load:    func(dir string) ([]session.Session, error) { return pi.LoadSessions(piDir, dir) },
			preview: func(output io.Writer, id string) error { return pi.Preview(output, piDir, id) },
			resume:  pi.Resume,
		},
		{
			name:    "codex",
			load:    func(dir string) ([]session.Session, error) { return codex.LoadSessions(codexDatabase, dir) },
			preview: func(output io.Writer, id string) error { return codex.Preview(output, codexDatabase, id) },
			resume:  codex.Resume,
		},
	}, nil
}
