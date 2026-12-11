package claude

import (
	"bufio"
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

	"github.com/farbodsalimi/wherewasai/internal/session"
)

type logEntry struct {
	Type        string `json:"type"`
	IsSidechain bool   `json:"isSidechain"`
	IsMeta      bool   `json:"isMeta"`
	Cwd         string `json:"cwd"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Locate returns the Claude sessions directory for currentDir, which must
// already have its symlinks resolved.
func Locate(currentDir string) (string, error) {
	claudeHome := os.Getenv("CLAUDE_CONFIG_DIR")
	if claudeHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("get home directory: %w", err)
		}
		claudeHome = filepath.Join(home, ".claude")
	}

	projects := filepath.Join(claudeHome, "projects")
	projectKey := nonAlphanumeric.ReplaceAllString(currentDir, "-")
	if len(projectKey) <= maxProjectKey {
		return filepath.Join(projects, projectKey), nil
	}
	// Claude Code truncates long keys and appends a hash suffix.
	matches, err := filepath.Glob(filepath.Join(projects, projectKey[:maxProjectKey]+"-*"))
	if err != nil || len(matches) == 0 {
		return filepath.Join(projects, projectKey), nil
	}
	return matches[0], nil
}

// maxProjectKey is the longest project key Claude Code uses unhashed.
const maxProjectKey = 200

// nonAlphanumeric matches the characters Claude Code replaces with "-" when
// naming a project's sessions directory.
var nonAlphanumeric = regexp.MustCompile(`[^a-zA-Z0-9]`)

// LoadSessions returns the sessions in directory that were started in
// currentDir, which must already have its symlinks resolved. Different
// directories can share a Claude project key, so each session's recorded cwd
// is checked; sessions that record no cwd are kept.
func LoadSessions(directory, currentDir string) ([]session.Session, error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read sessions directory: %w", err)
	}

	var sessions []session.Session
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".jsonl" {
			continue
		}

		path := filepath.Join(directory, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("inspect %s: %w", path, err)
		}
		prompts, cwd, err := readSession(path)
		if err != nil {
			return nil, err
		}
		if cwd != "" && !sameDir(cwd, currentDir) {
			continue
		}
		first := ""
		if len(prompts) > 0 {
			first = prompts[0]
		}
		sessions = append(sessions, session.Session{
			Provider: "claude",
			ID:       strings.TrimSuffix(entry.Name(), ".jsonl"),
			Modified: info.ModTime(),
			Prompt:   session.Summary(first),
			Prompts:  prompts,
		})
	}

	session.SortNewest(sessions)
	return sessions, nil
}

// Preview prints the conversation text of a session as markdown.
func Preview(output io.Writer, directory, id string) error {
	path := filepath.Join(directory, filepath.Base(id)+".jsonl")
	return eachEntry(path, func(entry logEntry) {
		if (entry.Type != "user" && entry.Type != "assistant") || entry.IsSidechain || entry.IsMeta {
			return
		}
		if text := strings.TrimSpace(cleanPrompt(parseContent(entry.Message.Content))); text != "" {
			role := "User"
			if entry.Type == "assistant" {
				role = "Assistant"
			}
			fmt.Fprintf(output, "## %s\n\n%s\n\n", role, text)
		}
	})
}

func Resume(id string) error {
	command, err := exec.LookPath("claude")
	if err != nil {
		return fmt.Errorf("find claude: %w", err)
	}
	return syscall.Exec(command, []string{"claude", "--resume", id}, os.Environ())
}

// readSession returns every prompt the user typed in a session, cleaned of
// harness markup, with whitespace collapsed, and the directory the session
// started in.
func readSession(path string) ([]string, string, error) {
	var prompts []string
	var cwd string
	err := eachEntry(path, func(entry logEntry) {
		if cwd == "" {
			cwd = entry.Cwd
		}
		if entry.Type != "user" || entry.IsSidechain || entry.IsMeta {
			return
		}
		prompt := strings.Join(strings.Fields(cleanPrompt(parseContent(entry.Message.Content))), " ")
		if prompt != "" {
			prompts = append(prompts, prompt)
		}
	})
	if err != nil {
		return nil, "", err
	}
	return prompts, cwd, nil
}

func sameDir(sessionDir, currentDir string) bool {
	if resolved, err := filepath.EvalSymlinks(sessionDir); err == nil {
		sessionDir = resolved
	}
	return filepath.Clean(sessionDir) == filepath.Clean(currentDir)
}

// eachEntry calls visit for every parseable line of a session file. Claude
// appends to sessions while it runs, so a torn or malformed line is skipped.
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

var (
	// noiseTags wrap text the harness injects into user messages.
	noiseTags = regexp.MustCompile(`(?s)<(system-reminder|ide_opened_file|ide_selection|local-command-stdout|local-command-stderr|local-command-caveat|command-message|task-notification)>.*?</(system-reminder|ide_opened_file|ide_selection|local-command-stdout|local-command-stderr|local-command-caveat|command-message|task-notification)>`)
	// commandTags wrap a slash command and its arguments; keep their contents.
	commandTags = regexp.MustCompile(`</?(command-name|command-args)>`)
)

func cleanPrompt(prompt string) string {
	prompt = noiseTags.ReplaceAllString(prompt, " ")
	return commandTags.ReplaceAllString(prompt, " ")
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
	for _, block := range blocks {
		if block.Type == "text" {
			return block.Text
		}
	}
	return ""
}
