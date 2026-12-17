// Package claude reads and resumes Claude Code sessions.
package claude

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/farbodsalimi/wherewasai/internal/session"
	"github.com/farbodsalimi/wherewasai/internal/transcript"
)

// maxProjectKey is the longest project key Claude Code uses unhashed.
const maxProjectKey = 200

var (
	// nonAlphanumeric matches the characters Claude Code replaces with "-"
	// when naming a project's sessions directory.
	nonAlphanumeric = regexp.MustCompile(`[^a-zA-Z0-9]`)
	// noiseTags wrap text the harness injects into user messages.
	noiseTags = regexp.MustCompile(
		`(?s)<(system-reminder|ide_opened_file|ide_selection|local-command-stdout|local-command-stderr|local-command-caveat|command-message|task-notification)>.*?</(system-reminder|ide_opened_file|ide_selection|local-command-stdout|local-command-stderr|local-command-caveat|command-message|task-notification)>`,
	)
	// commandTags wrap a slash command and its arguments; keep their contents.
	commandTags = regexp.MustCompile(`</?(command-name|command-args)>`)
)

type logEntry struct {
	Type        string `json:"type"`
	Timestamp   string `json:"timestamp"`
	Cwd         string `json:"cwd"`
	IsSidechain bool   `json:"isSidechain"`
	IsMeta      bool   `json:"isMeta"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// Locate returns the Claude sessions directory for currentDir, which must
// already have its symlinks resolved.
func Locate(currentDir string) (string, error) {
	projects, err := projectsDir()
	if err != nil {
		return "", err
	}
	projectKey := nonAlphanumeric.ReplaceAllString(currentDir, "-")
	if len(projectKey) <= maxProjectKey {
		return filepath.Join(projects, projectKey), nil
	}

	// Claude Code truncates long keys and appends a hash suffix, so several
	// directories can share a prefix. Pick the one holding this directory's
	// sessions.
	matches, err := filepath.Glob(filepath.Join(projects, projectKey[:maxProjectKey]+"-*"))
	if err != nil {
		return "", fmt.Errorf("find sessions directory: %w", err)
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	for _, match := range matches {
		sessions, err := LoadSessions(match, currentDir)
		if err != nil {
			return "", err
		}
		if len(sessions) > 0 {
			return match, nil
		}
	}
	return filepath.Join(projects, projectKey), nil
}

// Directories returns every project's sessions directory.
func Directories() ([]string, error) {
	projects, err := projectsDir()
	if err != nil {
		return nil, err
	}
	return transcript.Dirs(projects)
}

func projectsDir() (string, error) {
	claudeHome := os.Getenv("CLAUDE_CONFIG_DIR")
	if claudeHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("get home directory: %w", err)
		}
		claudeHome = filepath.Join(home, ".claude")
	}
	return filepath.Join(claudeHome, "projects"), nil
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
	for i, path := range paths {
		found, err := results[i].Value, results[i].Err
		if errors.Is(err, os.ErrNotExist) {
			continue // removed since the directory was read
		}
		if err != nil {
			// One unreadable file should not hide every other session.
			fmt.Fprintf(os.Stderr, "wherewasai: skipping %v\n", err)
			continue
		}
		// Different directories can map to the same project key, so check the
		// recorded cwd when there is one.
		if currentDir != "" && found.cwd != "" && !transcript.SameDir(found.cwd, currentDir) {
			continue
		}
		id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		sessions = append(sessions, session.New("claude", id, found.modified, found.prompts))
	}

	session.SortNewest(sessions)
	return sessions, nil
}

// Preview prints the conversation text of a session as markdown.
func Preview(output io.Writer, directory, id string) error {
	path := filepath.Join(directory, filepath.Base(id)+".jsonl")
	return transcript.Each(path, func(entry logEntry) {
		if !isConversation(entry) {
			return
		}
		role := "User"
		if entry.Type == "assistant" {
			role = "Assistant"
		}
		transcript.WriteTurn(output, role, cleanPrompt(transcript.Text(entry.Message.Content)))
	})
}

// Export writes the raw transcript of a session to output.
func Export(output io.Writer, directory, id string) error {
	return transcript.Copy(output, filepath.Join(directory, filepath.Base(id)+".jsonl"))
}

// Resume replaces the current process with claude resuming session id.
func Resume(id string) error {
	command, err := exec.LookPath("claude")
	if err != nil {
		return fmt.Errorf("find claude: %w", err)
	}
	return syscall.Exec(command, []string{"claude", "--resume", id}, os.Environ())
}

type sessionFile struct {
	cwd      string
	modified time.Time
	prompts  []string
}

// readSession parses a session file. Its cwd is the first one recorded, and it
// was last modified at its newest conversation entry.
func readSession(path string) (*sessionFile, error) {
	found := &sessionFile{}
	err := transcript.Each(path, func(entry logEntry) {
		if found.cwd == "" {
			found.cwd = entry.Cwd
		}
		if !isConversation(entry) {
			return
		}
		if activity, err := time.Parse(time.RFC3339Nano, entry.Timestamp); err == nil &&
			activity.After(found.modified) {
			found.modified = activity
		}
		if entry.Type == "user" {
			found.prompts = append(found.prompts, cleanPrompt(transcript.Text(entry.Message.Content)))
		}
	})
	if err != nil {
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

// isConversation reports whether entry is a main-thread user or assistant
// message, excluding subagents (sidechains) and skill expansions (meta).
func isConversation(entry logEntry) bool {
	return (entry.Type == "user" || entry.Type == "assistant") && !entry.IsSidechain && !entry.IsMeta
}

// cleanPrompt strips harness markup from a user message.
func cleanPrompt(prompt string) string {
	prompt = noiseTags.ReplaceAllString(prompt, " ")
	return commandTags.ReplaceAllString(prompt, " ")
}
