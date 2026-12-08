package opencode

import (
	"bytes"
	"database/sql"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLoadSessions(t *testing.T) {
	database := filepath.Join(t.TempDir(), "opencode.db")
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`CREATE TABLE session (id text PRIMARY KEY, parent_id text, directory text NOT NULL,
			time_updated integer NOT NULL, time_archived integer)`,
		`CREATE TABLE message (id text PRIMARY KEY, session_id text NOT NULL,
			time_created integer NOT NULL, data text NOT NULL)`,
		`CREATE TABLE part (id text PRIMARY KEY, message_id text NOT NULL, session_id text NOT NULL,
			data text NOT NULL)`,
		`INSERT INTO session VALUES
			('ses_old', NULL, '/repo', 1000, NULL),
			('ses_new', NULL, '/repo', 2000, NULL),
			('ses_child', 'ses_new', '/repo', 3000, NULL),
			('ses_archived', NULL, '/repo', 4000, 4000),
			('ses_elsewhere', NULL, '/other', 5000, NULL)`,
		`INSERT INTO message VALUES
			('msg_1', 'ses_new', 1, '{"role":"user"}'),
			('msg_2', 'ses_new', 2, '{"role":"assistant"}'),
			('msg_3', 'ses_new', 3, '{"role":"user"}')`,
		`INSERT INTO part VALUES
			('prt_1', 'msg_1', 'ses_new', '{"type":"text","text":"<system-reminder>x</system-reminder>","synthetic":true}'),
			('prt_2', 'msg_1', 'ses_new', '{"type":"text","text":"first\n  prompt"}'),
			('prt_3', 'msg_2', 'ses_new', '{"type":"reasoning","text":"thinking"}'),
			('prt_4', 'msg_2', 'ses_new', '{"type":"text","text":"answer"}'),
			('prt_5', 'msg_3', 'ses_new', '{"type":"text","text":"second"}')`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	sessions, err := LoadSessions(database, "/repo")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, session := range sessions {
		ids = append(ids, session.ID)
	}
	if want := []string{"ses_new", "ses_old"}; !slices.Equal(ids, want) {
		t.Fatalf("LoadSessions() IDs = %q, want %q", ids, want)
	}
	if want := []string{"first prompt", "second"}; !slices.Equal(sessions[0].Prompts, want) {
		t.Fatalf("Prompts = %q, want %q", sessions[0].Prompts, want)
	}
	if sessions[1].Prompt != "(no prompt)" {
		t.Fatalf("empty session Prompt = %q", sessions[1].Prompt)
	}

	var preview bytes.Buffer
	if err := Preview(&preview, database, "ses_new"); err != nil {
		t.Fatal(err)
	}
	if got := preview.String(); !strings.Contains(got, "## Assistant\n\nanswer") || strings.Contains(got, "thinking") {
		t.Fatalf("Preview() = %q", got)
	}
}

func TestLoadSessionsMissingDatabase(t *testing.T) {
	sessions, err := LoadSessions(filepath.Join(t.TempDir(), "missing.db"), "/repo")
	if err != nil || sessions != nil {
		t.Fatalf("LoadSessions() = %v, %v; want nil, nil", sessions, err)
	}
}
