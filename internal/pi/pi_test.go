package pi

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/farbodsalimi/wherewasai/internal/session"
)

const sessionContents = "" +
	`{"type":"session","version":3,"id":"abc","timestamp":"2026-01-01T10:00:00.000Z","cwd":"/work/project"}` + "\n" +
	`{"type":"model_change","timestamp":"2026-01-01T12:00:00.000Z"}` + "\n" +
	`{"type":"message","timestamp":"2026-01-01T10:01:00.000Z","message":{"role":"user","content":"first\nprompt"}}` + "\n" +
	`{"type":"message","timestamp":"2026-01-01T10:02:00.000Z","message":{"role":"assistant","content":[{"type":"text","text":"answer"}]}}` + "\n" +
	`{"type":"message","timestamp":"2026-01-01T10:03:00.000Z","message":{"role":"toolResult","content":"ignored"}}` + "\n" +
	`{"type":"message","timestamp":"2026-01-01T10:04:00.000Z","message":{"role":"user","content":[{"type":"image"},{"type":"text","text":"second"},{"type":"text","text":"part"}]}}` + "\n" +
	`{"type":"message","message":{"role":"user","content":"torn`

func writeFiles(t *testing.T, directory string, files map[string]string) {
	t.Helper()
	for name, contents := range files {
		path := filepath.Join(directory, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
	}
}

func header(id, cwd, timestamp string) string {
	return `{"type":"session","id":"` + id + `","timestamp":"` + timestamp + `","cwd":"` + cwd + `"}` + "\n"
}

func TestLoadSessions(t *testing.T) {
	at := func(hour, minute int) time.Time { return time.Date(2026, 1, 1, hour, minute, 0, 0, time.UTC) }

	tests := []struct {
		name  string
		files map[string]string
		want  []session.Session
	}{
		{
			name:  "parses prompts and last activity",
			files: map[string]string{"2026-01-01T10-00-00-000Z_abc.jsonl": sessionContents},
			want: []session.Session{
				session.New("pi", "abc", at(10, 4), []string{"first prompt", "second part"}),
			},
		},
		{
			name: "skips sessions started in another directory",
			files: map[string]string{
				"a_mine.jsonl":  header("mine", "/work/project", "2026-01-01T10:00:00Z"),
				"b_other.jsonl": header("other", "/elsewhere", "2026-01-01T11:00:00Z"),
			},
			want: []session.Session{session.New("pi", "mine", at(10, 0), nil)},
		},
		{
			name: "skips files without a header and ignores other files",
			files: map[string]string{
				"x_headless.jsonl": `{"type":"message","message":{"role":"user","content":"x"}}` + "\n",
				"notes.txt":        "ignored",
			},
		},
		{
			name: "missing directory has no sessions",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "sessions")
			writeFiles(t, directory, tt.files)

			got, err := LoadSessions(directory, "/work/project")
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPreview(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		want    string
		wantErr bool
	}{
		{
			name: "prints user and assistant turns",
			id:   "abc",
			want: "## User\n\nfirst\nprompt\n\n## Assistant\n\nanswer\n\n## User\n\nsecond\n\npart\n\n",
		},
		{
			name:    "missing session",
			id:      "missing",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			directory := t.TempDir()
			writeFiles(t, directory, map[string]string{"2026-01-01T10-00-00-000Z_abc.jsonl": sessionContents})

			var output bytes.Buffer
			err := Preview(&output, directory, tt.id)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, output.String())
		})
	}
}

func TestLocate(t *testing.T) {
	tests := []struct {
		name       string
		sessionEnv string
		settings   string
		currentDir string
		// want is relative to the agent directory, or absolute.
		want    string
		wantErr bool
	}{
		{
			name:       "per-project directory",
			currentDir: "/Users/me/my:project",
			want:       "sessions/--Users-me-my-project--",
		},
		{
			name:       "sessionDir setting",
			settings:   `{"sessionDir":"/custom/sessions"}`,
			currentDir: "/work",
			want:       "/custom/sessions",
		},
		{
			name:       "environment overrides setting and expands home",
			sessionEnv: "~/env-sessions",
			settings:   `{"sessionDir":"/custom/sessions"}`,
			currentDir: "/work",
			want:       "/home/env-sessions",
		},
		{
			name:       "invalid settings",
			settings:   `{`,
			currentDir: "/work",
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agentDir := t.TempDir()
			t.Setenv("HOME", "/home")
			t.Setenv("PI_CODING_AGENT_DIR", agentDir)
			t.Setenv("PI_CODING_AGENT_SESSION_DIR", tt.sessionEnv)
			if tt.settings != "" {
				writeFiles(t, agentDir, map[string]string{"settings.json": tt.settings})
			}

			got, err := Locate(tt.currentDir)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			want := tt.want
			if !filepath.IsAbs(want) {
				want = filepath.Join(agentDir, want)
			}
			assert.Equal(t, want, got)
		})
	}
}

func TestLoadSessionsSkipsUnreadableFiles(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "sessions")
	writeFiles(t, directory, map[string]string{
		"a_good.jsonl":       header("good", "/work/project", "2026-01-01T09:00:00Z"),
		"b_unreadable.jsonl": header("unreadable", "/work/project", "2026-01-01T10:00:00Z"),
	})
	require.NoError(t, os.Chmod(filepath.Join(directory, "b_unreadable.jsonl"), 0))
	if _, err := os.ReadFile(filepath.Join(directory, "b_unreadable.jsonl")); err == nil {
		t.Skip("file permissions are not enforced for this user")
	}

	got, err := LoadSessions(directory, "/work/project")
	require.NoError(t, err)
	assert.Equal(t, []session.Session{
		session.New("pi", "good", time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), nil),
	}, got)
}
