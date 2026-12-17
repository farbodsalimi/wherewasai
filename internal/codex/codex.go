// Package codex reads Codex sessions from its state database and rollout
// files.
package codex

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "modernc.org/sqlite"

	"github.com/farbodsalimi/wherewasai/internal/session"
	"github.com/farbodsalimi/wherewasai/internal/transcript"
)

// entry is one line of a rollout file. Newer Codex versions record each
// prompt and reply as an item_completed event; older ones only as
// response_item messages.
type entry struct {
	Type    string `json:"type"`
	Payload struct {
		Type    string          `json:"type"`
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
		Item    struct {
			Type    string          `json:"type"`
			Phase   string          `json:"phase"`
			Content json.RawMessage `json:"content"`
		} `json:"item"`
	} `json:"payload"`
}

// injectedPrefixes start the text blocks Codex adds to user messages.
var injectedPrefixes = []string{"# AGENTS.md instructions", "<environment_context>", "<user_instructions>"}

// Locate returns the path of the newest Codex state database, or "" when
// there is none. The file name carries a schema version, such as
// state_5.sqlite.
func Locate() (string, error) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("get home directory: %w", err)
		}
		home = filepath.Join(userHome, ".codex")
	}
	matches, err := filepath.Glob(filepath.Join(home, "state_*.sqlite"))
	if err != nil {
		return "", fmt.Errorf("find codex database: %w", err)
	}
	newest, newestVersion := "", -1
	for _, match := range matches {
		version, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(match), "state_"), ".sqlite"))
		if err == nil && version > newestVersion {
			newest, newestVersion = match, version
		}
	}
	return newest, nil
}

// LoadSessions returns the top-level, unarchived sessions started in
// directory, newest first. An empty directory matches every session. A
// missing database yields no sessions.
func LoadSessions(database, directory string) ([]session.Session, error) {
	if database == "" {
		return nil, nil
	}
	if _, err := os.Stat(database); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	db, err := open(database)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	// Subagent threads carry an agent role or a parent thread.
	rows, err := db.Query(`
		SELECT id, rollout_path, COALESCE(updated_at_ms, updated_at * 1000), first_user_message
		FROM threads
		WHERE (? = '' OR cwd = ?) AND archived = 0 AND agent_role IS NULL AND attached_thread_parent_id IS NULL`, directory, directory)
	if err != nil {
		return nil, fmt.Errorf("query codex threads: %w", err)
	}
	type thread struct {
		id, rollout, first string
		updated            int64
	}
	var threads []thread
	for rows.Next() {
		var t thread
		if err := rows.Scan(&t.id, &t.rollout, &t.updated, &t.first); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read codex thread: %w", err)
		}
		threads = append(threads, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read codex threads: %w", err)
	}

	paths := make([]string, len(threads))
	for i, t := range threads {
		paths[i] = t.rollout
	}
	results := transcript.ReadAll(paths, userPrompts)
	sessions := make([]session.Session, 0, len(threads))
	for i, t := range threads {
		prompts := results[i].Value
		// A missing or unreadable rollout still lists the session by the
		// first prompt the database recorded.
		if results[i].Err != nil || len(prompts) == 0 {
			prompts = []string{t.first}
		}
		sessions = append(sessions, session.New("codex", t.id, time.UnixMilli(t.updated), prompts))
	}
	session.SortNewest(sessions)
	return sessions, nil
}

// Preview prints the conversation text of a session as markdown.
func Preview(output io.Writer, database, id string) error {
	rollout, err := rolloutPath(database, id)
	if err != nil {
		return err
	}
	return eachTurn(rollout, func(role, text string) {
		heading := "User"
		if role == "assistant" {
			heading = "Assistant"
		}
		transcript.WriteTurn(output, heading, text)
	})
}

// Export writes the raw rollout transcript of a session to output.
func Export(output io.Writer, database, id string) error {
	rollout, err := rolloutPath(database, id)
	if err != nil {
		return err
	}
	return transcript.Copy(output, rollout)
}

func rolloutPath(database, id string) (string, error) {
	db, err := open(database)
	if err != nil {
		return "", err
	}
	defer db.Close()

	var rollout string
	if err := db.QueryRow(`SELECT rollout_path FROM threads WHERE id = ?`, id).Scan(&rollout); err != nil {
		return "", fmt.Errorf("find codex thread %s: %w", id, err)
	}
	return rollout, nil
}

func Resume(id string) error {
	command, err := exec.LookPath("codex")
	if err != nil {
		return fmt.Errorf("find codex: %w", err)
	}
	return syscall.Exec(command, []string{"codex", "resume", id}, os.Environ())
}

func open(database string) (*sql.DB, error) {
	// Codex keeps the database open in WAL mode, so read it read-only and
	// wait briefly for its writes instead of failing.
	dsn := (&url.URL{
		Scheme:   "file",
		Path:     database,
		RawQuery: "mode=ro&_pragma=busy_timeout(5000)",
	}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", database, err)
	}
	return db, nil
}

func userPrompts(path string) ([]string, error) {
	var prompts []string
	err := eachTurn(path, func(role, text string) {
		if role == "user" {
			prompts = append(prompts, text)
		}
	})
	return prompts, err
}

// eachTurn calls visit with the role and text of every user prompt and final
// assistant reply in a rollout file, in order. It reads item_completed
// events when the file has them and falls back to response_item messages.
// Assistant progress notes and harness-injected context are skipped.
func eachTurn(path string, visit func(role, text string)) error {
	var items, messages [][2]string
	err := transcript.Each(path, func(e entry) {
		switch {
		case e.Type == "event_msg" && e.Payload.Type == "item_completed":
			switch e.Payload.Item.Type {
			case "UserMessage":
				items = append(items, [2]string{"user", text(e.Payload.Item.Content)})
			case "AgentMessage":
				if e.Payload.Item.Phase != "commentary" {
					items = append(items, [2]string{"assistant", text(e.Payload.Item.Content)})
				}
			}
		case e.Type == "response_item" && e.Payload.Type == "message":
			if e.Payload.Role == "user" || e.Payload.Role == "assistant" {
				messages = append(messages, [2]string{e.Payload.Role, text(e.Payload.Content)})
			}
		}
	})
	if err != nil {
		return err
	}
	turns := items
	if len(turns) == 0 {
		turns = messages
	}
	for _, turn := range turns {
		if strings.TrimSpace(turn[1]) != "" {
			visit(turn[0], turn[1])
		}
	}
	return nil
}

// text joins the text blocks of message content by blank lines, dropping
// blocks Codex injected into user messages.
func text(content json.RawMessage) string {
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, block := range blocks {
		switch strings.ToLower(block.Type) {
		case "text", "input_text", "output_text":
		default:
			continue
		}
		if !injected(block.Text) {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

func injected(text string) bool {
	text = strings.TrimSpace(text)
	for _, prefix := range injectedPrefixes {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}
