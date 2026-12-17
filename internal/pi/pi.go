// Package pi reads and resumes pi coding agent sessions.
package pi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/farbodsalimi/wherewasai/internal/session"
	"github.com/farbodsalimi/wherewasai/internal/transcript"
)

type logEntry struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Cwd       string `json:"cwd"`
	Message   struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// Locate returns the pi sessions directory for currentDir. A session
// directory set by $PI_CODING_AGENT_SESSION_DIR or the sessionDir setting
// holds every project's sessions; otherwise each project has its own.
func Locate(currentDir string) (string, error) {
	agentDir, shared, err := sessionRoot()
	if err != nil || shared != "" {
		return shared, err
	}

	projectKey := strings.TrimPrefix(currentDir, string(filepath.Separator))
	projectKey = strings.NewReplacer("/", "-", `\`, "-", ":", "-").Replace(projectKey)
	return filepath.Join(agentDir, "sessions", "--"+projectKey+"--"), nil
}

// Directories returns every directory that holds pi sessions.
func Directories() ([]string, error) {
	agentDir, shared, err := sessionRoot()
	if err != nil {
		return nil, err
	}
	if shared != "" {
		return []string{shared}, nil
	}
	return transcript.Dirs(filepath.Join(agentDir, "sessions"))
}

// sessionRoot returns the agent directory and, when one is configured, the
// session directory shared by every project.
func sessionRoot() (agentDir, shared string, err error) {
	agentDir = os.Getenv("PI_CODING_AGENT_DIR")
	if agentDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", fmt.Errorf("get home directory: %w", err)
		}
		agentDir = filepath.Join(home, ".pi", "agent")
	}
	agentDir = expandHome(agentDir)

	if dir := os.Getenv("PI_CODING_AGENT_SESSION_DIR"); dir != "" {
		return agentDir, expandHome(dir), nil
	}
	shared, err = settingsSessionDir(filepath.Join(agentDir, "settings.json"))
	return agentDir, shared, err
}

// LoadSessions returns the sessions in directory that were started in
// currentDir, which must already have its symlinks resolved. An empty
// currentDir matches every session.
func LoadSessions(directory, currentDir string) ([]session.Session, error) {
	paths, err := transcript.Files(directory)
	if err != nil {
		return nil, err
	}

	var sessions []session.Session
	results := transcript.ReadAll(paths, readSession)
	for i := range paths {
		found, err := results[i].Value, results[i].Err
		if errors.Is(err, os.ErrNotExist) {
			continue // removed since the directory was read
		}
		if err != nil {
			// One unreadable file should not hide every other session.
			fmt.Fprintf(os.Stderr, "wherewasai: skipping %v\n", err)
			continue
		}
		if found == nil || (currentDir != "" && !transcript.SameDir(found.cwd, currentDir)) {
			continue
		}
		sessions = append(sessions, session.New("pi", found.id, found.modified, found.prompts))
	}

	session.SortNewest(sessions)
	return sessions, nil
}

// Preview prints the conversation text of a session as markdown.
func Preview(output io.Writer, directory, id string) error {
	path, err := findSession(directory, id)
	if err != nil {
		return err
	}
	return transcript.Each(path, func(entry logEntry) {
		if !isConversation(entry) {
			return
		}
		role := "User"
		if entry.Message.Role == "assistant" {
			role = "Assistant"
		}
		transcript.WriteTurn(output, role, transcript.Text(entry.Message.Content))
	})
}

// Export writes the raw transcript of a session to output.
func Export(output io.Writer, directory, id string) error {
	path, err := findSession(directory, id)
	if err != nil {
		return err
	}
	return transcript.Copy(output, path)
}

// Resume replaces the current process with pi resuming session id.
func Resume(id string) error {
	command, err := exec.LookPath("pi")
	if err != nil {
		return fmt.Errorf("find pi: %w", err)
	}
	return syscall.Exec(command, []string{"pi", "--session", id}, os.Environ())
}

type sessionFile struct {
	id       string
	cwd      string
	modified time.Time
	prompts  []string
}

// readSession parses a session file, or returns nil if it has no header. It
// was last modified at its newest message, or its start if it has none.
func readSession(path string) (*sessionFile, error) {
	var found *sessionFile
	err := transcript.Each(path, func(entry logEntry) {
		if found == nil {
			if entry.Type == "session" {
				found = &sessionFile{id: entry.ID, cwd: entry.Cwd}
				if started, err := time.Parse(time.RFC3339Nano, entry.Timestamp); err == nil {
					found.modified = started
				}
			}
			return
		}
		if entry.Type != "message" {
			return
		}
		if activity, err := time.Parse(time.RFC3339Nano, entry.Timestamp); err == nil &&
			activity.After(found.modified) {
			found.modified = activity
		}
		if entry.Message.Role == "user" {
			found.prompts = append(found.prompts, transcript.Text(entry.Message.Content))
		}
	})
	if err != nil || found == nil {
		return nil, err
	}
	if found.modified.IsZero() {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("inspect %s: %w", path, err)
		}
		found.modified = info.ModTime()
	}
	return found, nil
}

// isConversation reports whether entry is a user or assistant message.
func isConversation(entry logEntry) bool {
	return entry.Type == "message" && (entry.Message.Role == "user" || entry.Message.Role == "assistant")
}

// findSession returns the file for id. Files are named <timestamp>_<id>.jsonl.
func findSession(directory, id string) (string, error) {
	paths, err := transcript.Files(directory)
	if err != nil {
		return "", err
	}
	for _, path := range paths {
		if strings.HasSuffix(filepath.Base(path), "_"+id+".jsonl") {
			return path, nil
		}
	}
	return "", fmt.Errorf("session %s not found", id)
}

// settingsSessionDir returns the sessionDir from pi's settings file, if set.
func settingsSessionDir(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	var settings struct {
		SessionDir string `json:"sessionDir"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return "", fmt.Errorf("parse %s: %w", path, err)
	}
	if settings.SessionDir == "" {
		return "", nil
	}
	return expandHome(settings.SessionDir), nil
}

// expandHome replaces a leading ~ with the user's home directory.
func expandHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return path
}
