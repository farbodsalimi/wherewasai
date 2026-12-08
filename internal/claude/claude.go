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
	"sort"
	"strings"
	"syscall"
	"time"
)

type Session struct {
	ID       string
	Modified time.Time
	Prompt   string
	Prompts  []string
}

type logEntry struct {
	Type        string `json:"type"`
	IsSidechain bool   `json:"isSidechain"`
	IsMeta      bool   `json:"isMeta"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Locate returns the current directory and its Claude sessions directory.
func Locate() (string, string, error) {
	currentDir, err := os.Getwd()
	if err != nil {
		return "", "", fmt.Errorf("get current directory: %w", err)
	}
	if resolved, resolveErr := filepath.EvalSymlinks(currentDir); resolveErr == nil {
		currentDir = resolved
	}

	claudeHome := os.Getenv("CLAUDE_CONFIG_DIR")
	if claudeHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", fmt.Errorf("get home directory: %w", err)
		}
		claudeHome = filepath.Join(home, ".claude")
	}

	projectKey := strings.ReplaceAll(currentDir, string(filepath.Separator), "-")
	return currentDir, filepath.Join(claudeHome, "projects", projectKey), nil
}

func LoadSessions(directory string) ([]Session, error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read sessions directory: %w", err)
	}

	var sessions []Session
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".jsonl" {
			continue
		}

		path := filepath.Join(directory, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("inspect %s: %w", path, err)
		}
		prompts, err := userPrompts(path)
		if err != nil {
			return nil, err
		}
		first := ""
		if len(prompts) > 0 {
			first = prompts[0]
		}
		sessions = append(sessions, Session{
			ID:       strings.TrimSuffix(entry.Name(), ".jsonl"),
			Modified: info.ModTime(),
			Prompt:   normalizePrompt(first),
			Prompts:  prompts,
		})
	}

	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].Modified.Equal(sessions[j].Modified) {
			return sessions[i].ID < sessions[j].ID
		}
		return sessions[i].Modified.After(sessions[j].Modified)
	})
	return sessions, nil
}

// Preview prints the conversation text of a session as markdown.
func Preview(output io.Writer, directory, id string) error {
	file, err := os.Open(filepath.Join(directory, filepath.Base(id)+".jsonl"))
	if err != nil {
		return err
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	for {
		var entry logEntry
		if err := decoder.Decode(&entry); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("parse %s: %w", id, err)
		}
		if (entry.Type != "user" && entry.Type != "assistant") || entry.IsSidechain || entry.IsMeta {
			continue
		}
		if text := strings.TrimSpace(cleanPrompt(parseContent(entry.Message.Content))); text != "" {
			role := "User"
			if entry.Type == "assistant" {
				role = "Assistant"
			}
			fmt.Fprintf(output, "## %s\n\n%s\n\n", role, text)
		}
	}
}

func Resume(id string) error {
	command, err := exec.LookPath("claude")
	if err != nil {
		return fmt.Errorf("find claude: %w", err)
	}
	return syscall.Exec(command, []string{"claude", "--resume", id}, os.Environ())
}

// userPrompts returns every prompt the user typed in a session, cleaned of
// harness markup, with whitespace collapsed.
func userPrompts(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	var prompts []string
	decoder := json.NewDecoder(file)
	for {
		var entry logEntry
		if err := decoder.Decode(&entry); errors.Is(err, io.EOF) {
			return prompts, nil
		} else if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		if entry.Type != "user" || entry.IsSidechain || entry.IsMeta {
			continue
		}
		prompt := strings.Join(strings.Fields(cleanPrompt(parseContent(entry.Message.Content))), " ")
		if prompt != "" {
			prompts = append(prompts, prompt)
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

func normalizePrompt(prompt string) string {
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
