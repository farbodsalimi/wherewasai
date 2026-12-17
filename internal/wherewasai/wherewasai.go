package wherewasai

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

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
	export  func(output io.Writer, id string) error
}

// List prints a table of sessions for the current directory.
func List(output io.Writer) error {
	currentDir, sessions, _, err := load(false)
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
	currentDir, sessions, providers, err := load(false)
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

// manifestEntry describes one session in a backup's manifest.json.
type manifestEntry struct {
	Provider string    `json:"provider"`
	ID       string    `json:"id"`
	Updated  time.Time `json:"updated"`
	Prompt   string    `json:"prompt"`
	File     string    `json:"file"`
}

// Backup writes the sessions for the current directory, or every session
// when all is set, to a new zip file at path. Each session is stored as
// <provider>/<id>.jsonl next to a manifest.json listing them.
func Backup(output io.Writer, path string, all bool) (err error) {
	currentDir, sessions, providers, err := load(all)
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Fprintf(output, "No sessions found for %s\n", currentDir)
		return nil
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create backup: %w", err)
	}
	defer func() {
		if closeErr := file.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("write backup: %w", closeErr)
		}
		if err != nil {
			os.Remove(path)
		}
	}()

	archive := zip.NewWriter(file)
	manifest := make([]manifestEntry, 0, len(sessions))
	for _, session := range sessions {
		// Export to memory first so a failed session leaves no partial entry.
		var contents bytes.Buffer
		if err := providers[session.Provider].export(&contents, session.ID); err != nil {
			fmt.Fprintf(os.Stderr, "wherewasai: skipping %s session %s: %v\n", session.Provider, session.ID, err)
			continue
		}
		name := session.Provider + "/" + filepath.Base(session.ID) + ".jsonl"
		if err := writeEntry(archive, name, session.Modified, contents.Bytes()); err != nil {
			return err
		}
		manifest = append(manifest, manifestEntry{
			Provider: session.Provider,
			ID:       session.ID,
			Updated:  session.Modified,
			Prompt:   session.Prompt,
			File:     name,
		})
	}
	if len(manifest) == 0 {
		return errors.New("no sessions could be exported")
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}
	if err := writeEntry(archive, "manifest.json", time.Now(), append(data, '\n')); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return fmt.Errorf("write backup: %w", err)
	}

	fmt.Fprintf(output, "Backed up %d sessions for %s to %s\n", len(manifest), currentDir, path)
	return nil
}

func writeEntry(archive *zip.Writer, name string, modified time.Time, data []byte) error {
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified})
	if err != nil {
		return fmt.Errorf("write backup: %w", err)
	}
	if _, err := entry.Write(data); err != nil {
		return fmt.Errorf("write backup: %w", err)
	}
	return nil
}

// allDirs labels sessions loaded from every directory.
const allDirs = "all directories"

// load returns the current directory and every provider's sessions for it,
// newest first, or every session and allDirs when all is set. A provider
// that fails is reported and skipped.
func load(all bool) (string, []session.Session, map[string]provider, error) {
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
			export:  func(output io.Writer, id string) error { return claude.Export(output, claudeDir, id) },
		},
		{
			name:    "opencode",
			load:    func(dir string) ([]session.Session, error) { return opencode.LoadSessions(database, dir) },
			preview: func(output io.Writer, id string) error { return opencode.Preview(output, database, id) },
			resume:  opencode.Resume,
			export:  func(output io.Writer, id string) error { return opencode.Export(output, database, id) },
		},
		{
			name:    "pi",
			load:    func(dir string) ([]session.Session, error) { return pi.LoadSessions(piDir, dir) },
			preview: func(output io.Writer, id string) error { return pi.Preview(output, piDir, id) },
			resume:  pi.Resume,
			export:  func(output io.Writer, id string) error { return pi.Export(output, piDir, id) },
		},
		{
			name:    "codex",
			load:    func(dir string) ([]session.Session, error) { return codex.LoadSessions(codexDatabase, dir) },
			preview: func(output io.Writer, id string) error { return codex.Preview(output, codexDatabase, id) },
			resume:  codex.Resume,
			export:  func(output io.Writer, id string) error { return codex.Export(output, codexDatabase, id) },
		},
	}, nil
}

// allProviders returns providers that read every directory's sessions. The
// Claude and pi providers span several session directories, so they record
// which directory each session came from.
func allProviders() ([]provider, error) {
	providers, err := newProviders("")
	if err != nil {
		return nil, err
	}
	claudeDirs, err := claude.Directories()
	if err != nil {
		return nil, err
	}
	piDirs, err := pi.Directories()
	if err != nil {
		return nil, err
	}
	for i := range providers {
		switch providers[i].name {
		case "claude":
			providers[i] = spanDirs(providers[i], claudeDirs, claude.LoadSessions, claude.Export)
		case "pi":
			providers[i] = spanDirs(providers[i], piDirs, pi.LoadSessions, pi.Export)
		}
	}
	return providers, nil
}

// spanDirs makes p load sessions from every directory in dirs and export
// each one from the directory it was found in.
func spanDirs(
	p provider,
	dirs []string,
	load func(directory, currentDir string) ([]session.Session, error),
	export func(output io.Writer, directory, id string) error,
) provider {
	owners := make(map[string]string)
	p.load = func(currentDir string) ([]session.Session, error) {
		var sessions []session.Session
		for _, dir := range dirs {
			found, err := load(dir, currentDir)
			if err != nil {
				return nil, err
			}
			for _, s := range found {
				owners[s.ID] = dir
			}
			sessions = append(sessions, found...)
		}
		return sessions, nil
	}
	p.export = func(output io.Writer, id string) error { return export(output, owners[id], id) }
	return p
}
