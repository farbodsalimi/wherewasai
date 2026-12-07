package main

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

	fzf "github.com/junegunn/fzf/src"
)

type session struct {
	id       string
	modified time.Time
	prompt   string
	prompts  []string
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

func main() {
	var err error
	switch {
	case len(os.Args) > 1 && (os.Args[1] == "-f" || os.Args[1] == "--find"):
		err = find()
	case len(os.Args) > 2 && os.Args[1] == "preview":
		err = preview(os.Stdout, os.Args[2])
	default:
		err = run(os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(output io.Writer) error {
	currentDir, sessionsDir, err := locate()
	if err != nil {
		return err
	}
	sessions, err := loadSessions(sessionsDir)
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Fprintf(output, "No Claude sessions found for %s\n", currentDir)
		return nil
	}

	fmt.Fprintf(output, "Claude sessions for %s\n\n", currentDir)
	fmt.Fprintf(output, "%-36s  %-19s  %s\n", "SESSION ID", "LAST UPDATED", "FIRST PROMPT")
	for _, session := range sessions {
		fmt.Fprintf(output, "%-36s  %-19s  %s\n",
			session.id,
			session.modified.Format("2006-01-02 15:04:05"),
			session.prompt,
		)
	}
	return nil
}

// find opens an embedded fzf picker over the sessions and resumes the chosen one.
func find() error {
	currentDir, sessionsDir, err := locate()
	if err != nil {
		return err
	}
	sessions, err := loadSessions(sessionsDir)
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Printf("No Claude sessions found for %s\n", currentDir)
		return nil
	}

	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}
	options, err := fzf.ParseOptions(true, []string{
		"--delimiter=\t",
		"--with-nth=2..",
		"--nth=2",
		"--tiebreak=index",
		"--preview=" + shellQuote(executable) + " preview {1}",
		"--preview-window=right:60%:wrap",
	})
	if err != nil {
		return fmt.Errorf("configure fzf: %w", err)
	}

	input := make(chan string)
	output := make(chan string, 1)
	options.Input = input
	options.Output = output
	go func() {
		defer close(input)
		// One line per prompt, so matches stay readable and rank by score.
		for _, session := range sessions {
			for _, prompt := range session.prompts {
				input <- session.id + "\t" + session.modified.Format("2006-01-02 15:04") + "\t" + prompt
			}
		}
	}()

	code, err := fzf.Run(options)
	if err != nil {
		return fmt.Errorf("run fzf: %w", err)
	}
	if code != fzf.ExitOk {
		return nil
	}
	id, _, _ := strings.Cut(<-output, "\t")

	claude, err := exec.LookPath("claude")
	if err != nil {
		return fmt.Errorf("find claude: %w", err)
	}
	return syscall.Exec(claude, []string{"claude", "--resume", id}, os.Environ())
}

// preview prints the conversation text of a session for the fzf preview pane.
func preview(output io.Writer, id string) error {
	_, sessionsDir, err := locate()
	if err != nil {
		return err
	}
	file, err := os.Open(filepath.Join(sessionsDir, filepath.Base(id)+".jsonl"))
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
			fmt.Fprintf(output, "── %s\n%s\n\n", entry.Type, text)
		}
	}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// locate returns the current directory and its Claude sessions directory.
func locate() (string, string, error) {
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

func loadSessions(directory string) ([]session, error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read sessions directory: %w", err)
	}

	var sessions []session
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
		sessions = append(sessions, session{
			id:       strings.TrimSuffix(entry.Name(), ".jsonl"),
			modified: info.ModTime(),
			prompt:   normalizePrompt(first),
			prompts:  prompts,
		})
	}

	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].modified.Equal(sessions[j].modified) {
			return sessions[i].id < sessions[j].id
		}
		return sessions[i].modified.After(sessions[j].modified)
	})
	return sessions, nil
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
