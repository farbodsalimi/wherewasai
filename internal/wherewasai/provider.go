package wherewasai

import (
	"io"

	"github.com/farbodsalimi/wherewasai/internal/claude"
	"github.com/farbodsalimi/wherewasai/internal/codex"
	"github.com/farbodsalimi/wherewasai/internal/opencode"
	"github.com/farbodsalimi/wherewasai/internal/pi"
	"github.com/farbodsalimi/wherewasai/internal/session"
)

// provider reads and resumes one AI coding tool's sessions.
type provider struct {
	name    string
	load    func(currentDir string) ([]session.Session, error)
	preview func(output io.Writer, id string) error
	resume  func(id string) error
	export  func(output io.Writer, id string) error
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
