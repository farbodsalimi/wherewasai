// Package pi reads and resumes pi coding agent sessions.
package pi

import (
	"bufio"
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

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Locate returns the pi sessions directory for currentDir. A session
// directory set by $PI_CODING_AGENT_SESSION_DIR or the sessionDir setting
// holds every project's sessions; otherwise each project has its own.
func Locate(currentDir string) (string, error) {
	agentDir := os.Getenv("PI_CODING_AGENT_DIR")
	if agentDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("get home directory: %w", err)
		}
		agentDir = filepath.Join(home, ".pi", "agent")
	}
	agentDir = expandHome(agentDir)

	if dir := os.Getenv("PI_CODING_AGENT_SESSION_DIR"); dir != "" {
		return expandHome(dir), nil
	}
	if dir, err := settingsSessionDir(filepath.Join(agentDir, "settings.json")); err != nil {
		return "", err
	} else if dir != "" {
		return dir, nil
	}

	projectKey := strings.TrimPrefix(currentDir, string(filepath.Separator))
	projectKey = strings.NewReplacer("/", "-", `\`, "-", ":", "-").Replace(projectKey)
	return filepath.Join(agentDir, "sessions", "--"+projectKey+"--"), nil
}

// LoadSessions returns the sessions in directory that were started in
// currentDir, which must already have its symlinks resolved.
func LoadSessions(directory, currentDir string) ([]session.Session, error) {
	paths, err := sessionFiles(directory)
	if err != nil {
		return nil, err
	}

	var sessions []session.Session
	for _, path := range paths {
		found, err := readSession(path)
		if err != nil {
			return nil, err
		}
		if found == nil || !sameDir(found.cwd, currentDir) {
			continue
		}
		first := ""
		if len(found.prompts) > 0 {
			first = found.prompts[0]
		}
		sessions = append(sessions, session.Session{
			Provider: "pi",
			ID:       found.id,
			Modified: found.modified,
			Prompt:   session.Summary(first),
			Prompts:  found.prompts,
		})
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
	return eachEntry(path, func(entry logEntry) {
		if entry.Type != "message" || (entry.Message.Role != "user" && entry.Message.Role != "assistant") {
			return
		}
		if text := strings.TrimSpace(parseContent(entry.Message.Content)); text != "" {
			role := "User"
			if entry.Message.Role == "assistant" {
				role = "Assistant"
			}
			fmt.Fprintf(output, "## %s\n\n%s\n\n", role, text)
		}
	})
}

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

// readSession parses a session file, or returns nil if it has no header.
func readSession(path string) (*sessionFile, error) {
	var found *sessionFile
	err := eachEntry(path, func(entry logEntry) {
		if found == nil {
			if entry.Type != "session" {
				return
			}
			found = &sessionFile{id: entry.ID, cwd: entry.Cwd}
			if headerTime, err := time.Parse(time.RFC3339Nano, entry.Timestamp); err == nil {
				found.modified = headerTime
			}
			return
		}
		if entry.Type != "message" {
			return
		}
		if activity, err := time.Parse(time.RFC3339Nano, entry.Timestamp); err == nil && activity.After(found.modified) {
			found.modified = activity
		}
		if entry.Message.Role != "user" {
			return
		}
		if prompt := strings.Join(strings.Fields(parseContent(entry.Message.Content)), " "); prompt != "" {
			found.prompts = append(found.prompts, prompt)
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

// eachEntry calls visit for every parseable line of a session file. pi
// appends to sessions while it runs, so a torn last line is skipped.
func eachEntry(path string, visit func(logEntry)) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadBytes('\n')
		var entry logEntry
		if len(line) > 0 && json.Unmarshal(line, &entry) == nil {
			visit(entry)
		}
		if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
	}
}

func sessionFiles(directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read sessions directory: %w", err)
	}
	var paths []string
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".jsonl" {
			paths = append(paths, filepath.Join(directory, entry.Name()))
		}
	}
	return paths, nil
}

// findSession returns the file for id. Files are named <timestamp>_<id>.jsonl.
func findSession(directory, id string) (string, error) {
	paths, err := sessionFiles(directory)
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

func sameDir(sessionDir, currentDir string) bool {
	if sessionDir == "" {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(sessionDir); err == nil {
		sessionDir = resolved
	}
	return filepath.Clean(sessionDir) == filepath.Clean(currentDir)
}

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

func parseContent(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}

	var blocks []contentBlock
	if json.Unmarshal(content, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, block := range blocks {
		if block.Type == "text" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, " ")
}
