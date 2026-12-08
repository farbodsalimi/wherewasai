// Package opencode reads OpenCode sessions from its SQLite database.
package opencode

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
	"strings"
	"syscall"
	"time"

	_ "modernc.org/sqlite"

	"github.com/farbodsalimi/wherewasai/internal/session"
)

type part struct {
	Type      string `json:"type"`
	Text      string `json:"text"`
	Synthetic bool   `json:"synthetic"`
	Ignored   bool   `json:"ignored"`
}

// Locate returns the path of the OpenCode database.
func Locate() (string, error) {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("get home directory: %w", err)
		}
		dataHome = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dataHome, "opencode", "opencode.db"), nil
}

// LoadSessions returns the top-level, unarchived sessions started in
// directory, newest first. A missing database yields no sessions.
func LoadSessions(database, directory string) ([]session.Session, error) {
	if _, err := os.Stat(database); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	db, err := open(database)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT id, time_updated FROM session
		WHERE directory = ? AND parent_id IS NULL AND time_archived IS NULL`, directory)
	if err != nil {
		return nil, fmt.Errorf("query opencode sessions: %w", err)
	}
	var sessions []session.Session
	for rows.Next() {
		var id string
		var updated int64
		if err := rows.Scan(&id, &updated); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read opencode session: %w", err)
		}
		sessions = append(sessions, session.Session{
			Provider: "opencode",
			ID:       id,
			Modified: time.UnixMilli(updated),
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read opencode sessions: %w", err)
	}

	for i := range sessions {
		prompts, err := userPrompts(db, sessions[i].ID)
		if err != nil {
			return nil, err
		}
		sessions[i].Prompts = prompts
		if len(prompts) > 0 {
			sessions[i].Prompt = prompts[0]
		}
		sessions[i].Prompt = session.Summary(sessions[i].Prompt)
	}
	session.SortNewest(sessions)
	return sessions, nil
}

// Preview prints the conversation text of a session as markdown.
func Preview(output io.Writer, database, id string) error {
	db, err := open(database)
	if err != nil {
		return err
	}
	defer db.Close()

	return eachMessage(db, id, func(role, text string) {
		heading := "User"
		if role == "assistant" {
			heading = "Assistant"
		}
		fmt.Fprintf(output, "## %s\n\n%s\n\n", heading, text)
	})
}

func Resume(id string) error {
	command, err := exec.LookPath("opencode")
	if err != nil {
		return fmt.Errorf("find opencode: %w", err)
	}
	return syscall.Exec(command, []string{"opencode", "--session", id}, os.Environ())
}

func open(database string) (*sql.DB, error) {
	// OpenCode keeps the database open in WAL mode, so read it read-only and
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

// userPrompts returns every prompt the user typed in a session, with
// whitespace collapsed.
func userPrompts(db *sql.DB, id string) ([]string, error) {
	var prompts []string
	err := eachMessage(db, id, func(role, text string) {
		if role == "user" {
			prompts = append(prompts, strings.Join(strings.Fields(text), " "))
		}
	})
	return prompts, err
}

// eachMessage calls visit with the role and text of every user and assistant
// message in a session, in order. Harness-injected and tool parts are skipped.
func eachMessage(db *sql.DB, id string, visit func(role, text string)) error {
	rows, err := db.Query(`
		SELECT m.id, json_extract(m.data, '$.role'), p.data
		FROM part p JOIN message m ON m.id = p.message_id
		WHERE p.session_id = ?
		ORDER BY m.time_created, m.id, p.id`, id)
	if err != nil {
		return fmt.Errorf("query opencode session %s: %w", id, err)
	}
	defer rows.Close()

	var messageID, role string
	var texts []string
	flush := func() {
		if text := strings.TrimSpace(strings.Join(texts, "\n\n")); text != "" {
			visit(role, text)
		}
		texts = nil
	}
	for rows.Next() {
		var nextID string
		var nextRole sql.NullString
		var data []byte
		if err := rows.Scan(&nextID, &nextRole, &data); err != nil {
			return fmt.Errorf("read opencode session %s: %w", id, err)
		}
		if nextID != messageID {
			flush()
			messageID, role = nextID, nextRole.String
		}
		var p part
		if json.Unmarshal(data, &p) != nil || p.Type != "text" || p.Synthetic || p.Ignored {
			continue
		}
		if role == "user" || role == "assistant" {
			texts = append(texts, p.Text)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read opencode session %s: %w", id, err)
	}
	flush()
	return nil
}
