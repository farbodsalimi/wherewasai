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
// directory, newest first. An empty directory matches every session. A
// missing database yields no sessions.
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
		WHERE (?1 = '' OR directory = ?1) AND parent_id IS NULL AND time_archived IS NULL`, directory)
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

	prompts, err := userPrompts(db, directory)
	if err != nil {
		return nil, err
	}
	for i := range sessions {
		sessions[i] = session.New("opencode", sessions[i].ID, sessions[i].Modified, prompts[sessions[i].ID])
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

	return eachMessage(db, "p.session_id = ?", id, func(_, role, text string) {
		heading := "User"
		if role == "assistant" {
			heading = "Assistant"
		}
		fmt.Fprintf(output, "## %s\n\n%s\n\n", heading, text)
	})
}

// Export writes a session to output as JSON lines: the session row, then
// each message followed by its parts, with OpenCode's stored data verbatim.
func Export(output io.Writer, database, id string) error {
	db, err := open(database)
	if err != nil {
		return err
	}
	defer db.Close()

	encoder := json.NewEncoder(output)
	encoder.SetEscapeHTML(false)
	row, err := sessionRow(db, id)
	if err != nil {
		return err
	}
	if err := encoder.Encode(map[string]any{"type": "session", "data": row}); err != nil {
		return fmt.Errorf("write opencode session: %w", err)
	}

	parts := make(map[string][]map[string]any)
	rows, err := db.Query(`SELECT id, message_id, data FROM part WHERE session_id = ? ORDER BY id`, id)
	if err != nil {
		return fmt.Errorf("query opencode parts: %w", err)
	}
	for rows.Next() {
		var partID, messageID string
		var data []byte
		if err := rows.Scan(&partID, &messageID, &data); err != nil {
			rows.Close()
			return fmt.Errorf("read opencode part: %w", err)
		}
		parts[messageID] = append(parts[messageID],
			map[string]any{"type": "part", "id": partID, "message_id": messageID, "data": rawJSON(data)})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read opencode parts: %w", err)
	}

	rows, err = db.Query(`SELECT id, time_created, data FROM message WHERE session_id = ? ORDER BY time_created, id`, id)
	if err != nil {
		return fmt.Errorf("query opencode messages: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var messageID string
		var created int64
		var data []byte
		if err := rows.Scan(&messageID, &created, &data); err != nil {
			return fmt.Errorf("read opencode message: %w", err)
		}
		lines := append([]map[string]any{
			{"type": "message", "id": messageID, "time_created": created, "data": rawJSON(data)},
		}, parts[messageID]...)
		for _, line := range lines {
			if err := encoder.Encode(line); err != nil {
				return fmt.Errorf("write opencode message: %w", err)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read opencode messages: %w", err)
	}
	return nil
}

// sessionRow returns every column of a session row, keyed by column name.
func sessionRow(db *sql.DB, id string) (map[string]any, error) {
	rows, err := db.Query(`SELECT * FROM session WHERE id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("query opencode session: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("read opencode session: %w", err)
		}
		return nil, fmt.Errorf("session %s not found", id)
	}
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("read opencode session: %w", err)
	}
	values := make([]any, len(columns))
	pointers := make([]any, len(columns))
	for i := range values {
		pointers[i] = &values[i]
	}
	if err := rows.Scan(pointers...); err != nil {
		return nil, fmt.Errorf("read opencode session: %w", err)
	}
	row := make(map[string]any, len(columns))
	for i, column := range columns {
		if bytes, ok := values[i].([]byte); ok {
			values[i] = string(bytes)
		}
		row[column] = values[i]
	}
	return row, nil
}

// rawJSON keeps valid JSON as is and stores anything else as a string.
func rawJSON(data []byte) any {
	if json.Valid(data) {
		return json.RawMessage(data)
	}
	return string(data)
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

// userPrompts returns every prompt the user typed in each top-level,
// unarchived session started in directory, keyed by session ID. One query
// covers every session, so startup does not run a query per session.
func userPrompts(db *sql.DB, directory string) (map[string][]string, error) {
	prompts := make(map[string][]string)
	err := eachMessage(db, `p.session_id IN (
		SELECT id FROM session
		WHERE (?1 = '' OR directory = ?1) AND parent_id IS NULL AND time_archived IS NULL)`, directory,
		func(sessionID, role, text string) {
			if role == "user" {
				prompts[sessionID] = append(prompts[sessionID], text)
			}
		})
	return prompts, err
}

// eachMessage calls visit with the session, role and text of every user and
// assistant message whose parts match where, in order within each session.
// Harness-injected and tool parts are skipped.
func eachMessage(db *sql.DB, where string, arg any, visit func(sessionID, role, text string)) error {
	rows, err := db.Query(`
		SELECT p.session_id, m.id, json_extract(m.data, '$.role'), p.data
		FROM part p JOIN message m ON m.id = p.message_id
		WHERE `+where+`
		ORDER BY p.session_id, m.time_created, m.id, p.id`, arg)
	if err != nil {
		return fmt.Errorf("query opencode messages: %w", err)
	}
	defer rows.Close()

	var sessionID, messageID, role string
	var texts []string
	flush := func() {
		if text := strings.TrimSpace(strings.Join(texts, "\n\n")); text != "" {
			visit(sessionID, role, text)
		}
		texts = nil
	}
	for rows.Next() {
		var nextSessionID, nextID string
		var nextRole sql.NullString
		var data []byte
		if err := rows.Scan(&nextSessionID, &nextID, &nextRole, &data); err != nil {
			return fmt.Errorf("read opencode messages: %w", err)
		}
		if nextID != messageID {
			flush()
			sessionID, messageID, role = nextSessionID, nextID, nextRole.String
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
		return fmt.Errorf("read opencode messages: %w", err)
	}
	flush()
	return nil
}
