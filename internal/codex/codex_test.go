package codex

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// itemRollout records turns as item_completed events, as newer Codex
// versions do, alongside the response_item messages with injected context.
const itemRollout = `{"type":"session_meta","payload":{"id":"new","cwd":"/repo"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"# AGENTS.md instructions for /repo"},{"type":"input_text","text":"<environment_context>x</environment_context>"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"first\n  prompt"}]}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage","content":[{"type":"text","text":"first\n  prompt"}]}}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage","phase":"commentary","content":[{"type":"Text","text":"looking around"}]}}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution"}}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage","phase":"final_answer","content":[{"type":"Text","text":"answer"}]}}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage","content":[{"type":"text","text":"second"}]}}}
{"type":"event_msg","payload":{"type":"item_comp`

// messageRollout has only response_item messages, as older Codex versions
// write.
const messageRollout = `{"type":"session_meta","payload":{"id":"old","cwd":"/repo"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>x</environment_context>"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"legacy prompt"}]}}
{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"legacy answer"}]}}
`

// newDatabase creates a Codex state database with threads in /repo and
// /other, and the rollout files they point to.
func newDatabase(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	rollouts := map[string]string{"new.jsonl": itemRollout, "old.jsonl": messageRollout}
	for name, content := range rollouts {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	rollout := func(name string) string { return "'" + filepath.Join(dir, name) + "'" }

	database := filepath.Join(dir, "state_5.sqlite")
	db, err := sql.Open("sqlite", database)
	require.NoError(t, err)
	defer db.Close()

	statements := []string{
		`CREATE TABLE threads (id TEXT PRIMARY KEY, rollout_path TEXT NOT NULL, updated_at INTEGER NOT NULL,
			cwd TEXT NOT NULL, archived INTEGER NOT NULL DEFAULT 0, first_user_message TEXT NOT NULL DEFAULT '',
			agent_role TEXT, updated_at_ms INTEGER, attached_thread_parent_id TEXT)`,
		`INSERT INTO threads VALUES
			('old', ` + rollout("old.jsonl") + `, 1, '/repo', 0, 'legacy prompt', NULL, NULL, NULL),
			('new', ` + rollout("new.jsonl") + `, 2, '/repo', 0, 'first prompt', NULL, 2000, NULL),
			('missing', ` + rollout("missing.jsonl") + `, 3, '/repo', 0, 'remembered prompt', NULL, 3000, NULL),
			('subagent', ` + rollout("new.jsonl") + `, 4, '/repo', 0, '', 'explorer', 4000, NULL),
			('attached', ` + rollout("new.jsonl") + `, 5, '/repo', 0, '', NULL, 5000, 'new'),
			('archived', ` + rollout("new.jsonl") + `, 6, '/repo', 1, '', NULL, 6000, NULL),
			('elsewhere', ` + rollout("old.jsonl") + `, 7, '/other', 0, '', NULL, 7000, NULL)`,
	}
	for _, statement := range statements {
		_, err := db.Exec(statement)
		require.NoError(t, err)
	}
	return database
}

func TestLocate(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  string
	}{
		{
			name:  "picks the newest schema version",
			files: []string{"state_5.sqlite", "state_12.sqlite", "state_x.sqlite", "logs_2.sqlite"},
			want:  "state_12.sqlite",
		},
		{name: "no database", files: []string{"logs_2.sqlite"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("CODEX_HOME", home)
			for _, name := range tt.files {
				require.NoError(t, os.WriteFile(filepath.Join(home, name), nil, 0o600))
			}

			got, err := Locate()
			require.NoError(t, err)
			if tt.want == "" {
				assert.Empty(t, got)
			} else {
				assert.Equal(t, filepath.Join(home, tt.want), got)
			}
		})
	}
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
		want       []summary
	}{
		{
			name:       "skips subagent, attached and archived threads",
			currentDir: "/repo",
			want: []summary{
				{ID: "missing", Prompt: "remembered prompt", Prompts: []string{"remembered prompt"}},
				{ID: "new", Prompt: "first prompt", Prompts: []string{"first prompt", "second"}},
				{ID: "old", Prompt: "legacy prompt", Prompts: []string{"legacy prompt"}},
			},
		},
		{
			name:       "matches only the current directory",
			currentDir: "/other",
			want:       []summary{{ID: "elsewhere", Prompt: "legacy prompt", Prompts: []string{"legacy prompt"}}},
		},
		{
			name:       "empty directory matches every directory",
			currentDir: "",
			want: []summary{
				{ID: "elsewhere", Prompt: "legacy prompt", Prompts: []string{"legacy prompt"}},
				{ID: "missing", Prompt: "remembered prompt", Prompts: []string{"remembered prompt"}},
				{ID: "new", Prompt: "first prompt", Prompts: []string{"first prompt", "second"}},
				{ID: "old", Prompt: "legacy prompt", Prompts: []string{"legacy prompt"}},
			},
		},
		{
			name:       "no sessions",
			currentDir: "/none",
		},
	}

	database := newDatabase(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessions, err := LoadSessions(database, tt.currentDir)
			require.NoError(t, err)

			var got []summary
			for _, s := range sessions {
				got = append(got, summary{ID: s.ID, Prompt: s.Prompt, Prompts: s.Prompts})
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestLoadSessionsMissingDatabase(t *testing.T) {
	tests := []struct {
		name     string
		database string
	}{
		{name: "no database found", database: ""},
		{name: "database removed", database: filepath.Join(t.TempDir(), "state_5.sqlite")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessions, err := LoadSessions(tt.database, "/repo")
			require.NoError(t, err)
			assert.Nil(t, sessions)
		})
	}
}

func TestPreview(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		contains   []string
		notContain []string
		wantErr    bool
	}{
		{
			name:       "prints prompts and final replies from completed items",
			id:         "new",
			contains:   []string{"## User\n\nfirst\n  prompt", "## Assistant\n\nanswer", "## User\n\nsecond"},
			notContain: []string{"looking around", "AGENTS.md", "environment_context"},
		},
		{
			name:       "falls back to response messages",
			id:         "old",
			contains:   []string{"## User\n\nlegacy prompt", "## Assistant\n\nlegacy answer"},
			notContain: []string{"environment_context"},
		},
		{name: "unknown thread", id: "nope", wantErr: true},
		{name: "missing rollout", id: "missing", wantErr: true},
	}

	database := newDatabase(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			err := Preview(&output, database, tt.id)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			for _, want := range tt.contains {
				assert.Contains(t, output.String(), want)
			}
			for _, unwanted := range tt.notContain {
				assert.NotContains(t, output.String(), unwanted)
			}
			assert.Equal(t, len(tt.contains), strings.Count(output.String(), "## "))
		})
	}
}

func TestExport(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		want    string
		wantErr bool
	}{
		{name: "copies the rollout", id: "old", want: messageRollout},
		{name: "unknown thread", id: "nope", wantErr: true},
		{name: "missing rollout", id: "missing", wantErr: true},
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
			assert.Equal(t, tt.want, output.String())
		})
	}
}
