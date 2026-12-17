package opencode

import (
	"bytes"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newDatabase creates an OpenCode database with sessions in /repo and /other.
func newDatabase(t *testing.T) string {
	t.Helper()
	database := filepath.Join(t.TempDir(), "opencode.db")
	db, err := sql.Open("sqlite", database)
	require.NoError(t, err)
	defer db.Close()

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
		_, err := db.Exec(statement)
		require.NoError(t, err)
	}
	return database
}

func TestLoadSessions(t *testing.T) {
	type summary struct {
		ID      string
		Prompt  string
		Prompts []string
	}

	tests := []struct {
		name       string
		currentDir string
		missingDB  bool
		want       []summary
	}{
		{
			name:       "skips child and archived sessions",
			currentDir: "/repo",
			want: []summary{
				{ID: "ses_new", Prompt: "first prompt", Prompts: []string{"first prompt", "second"}},
				{ID: "ses_old", Prompt: "(no prompt)"},
			},
		},
		{
			name:       "matches only the current directory",
			currentDir: "/other",
			want:       []summary{{ID: "ses_elsewhere", Prompt: "(no prompt)"}},
		},
		{
			name:       "empty directory matches every directory",
			currentDir: "",
			want: []summary{
				{ID: "ses_elsewhere", Prompt: "(no prompt)"},
				{ID: "ses_new", Prompt: "first prompt", Prompts: []string{"first prompt", "second"}},
				{ID: "ses_old", Prompt: "(no prompt)"},
			},
		},
		{
			name:       "no sessions",
			currentDir: "/none",
		},
		{
			name:       "missing database has no sessions",
			currentDir: "/repo",
			missingDB:  true,
		},
	}

	database := newDatabase(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := database
			if tt.missingDB {
				path = filepath.Join(t.TempDir(), "missing.db")
			}
			sessions, err := LoadSessions(path, tt.currentDir)
			require.NoError(t, err)

			var got []summary
			for _, s := range sessions {
				got = append(got, summary{ID: s.ID, Prompt: s.Prompt, Prompts: s.Prompts})
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPreview(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		contains   []string
		notContain []string
	}{
		{
			name:       "prints text and skips reasoning and synthetic parts",
			id:         "ses_new",
			contains:   []string{"## User\n\nfirst\n  prompt", "## Assistant\n\nanswer", "## User\n\nsecond"},
			notContain: []string{"thinking", "system-reminder"},
		},
		{
			name:       "session without messages",
			id:         "ses_old",
			notContain: []string{"##"},
		},
	}

	database := newDatabase(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			require.NoError(t, Preview(&output, database, tt.id))
			for _, want := range tt.contains {
				assert.Contains(t, output.String(), want)
			}
			for _, unwanted := range tt.notContain {
				assert.NotContains(t, output.String(), unwanted)
			}
		})
	}
}

func TestExport(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		want    []string
		wantErr bool
	}{
		{
			name: "writes the session, then each message and its parts",
			id:   "ses_new",
			want: []string{
				`{"data":{"directory":"/repo","id":"ses_new","parent_id":null,"time_archived":null,"time_updated":2000},"type":"session"}`,
				`{"data":{"role":"user"},"id":"msg_1","time_created":1,"type":"message"}`,
				`{"data":{"type":"text","text":"<system-reminder>x</system-reminder>","synthetic":true},"id":"prt_1","message_id":"msg_1","type":"part"}`,
				`{"data":{"type":"text","text":"first\n  prompt"},"id":"prt_2","message_id":"msg_1","type":"part"}`,
				`{"data":{"role":"assistant"},"id":"msg_2","time_created":2,"type":"message"}`,
				`{"data":{"type":"reasoning","text":"thinking"},"id":"prt_3","message_id":"msg_2","type":"part"}`,
				`{"data":{"type":"text","text":"answer"},"id":"prt_4","message_id":"msg_2","type":"part"}`,
				`{"data":{"role":"user"},"id":"msg_3","time_created":3,"type":"message"}`,
				`{"data":{"type":"text","text":"second"},"id":"prt_5","message_id":"msg_3","type":"part"}`,
			},
		},
		{name: "unknown session", id: "nope", wantErr: true},
	}

	database := newDatabase(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			err := Export(&output, database, tt.id)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, strings.Split(strings.TrimSpace(output.String()), "\n"))
		})
	}
}
