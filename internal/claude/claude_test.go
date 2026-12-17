package claude

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/farbodsalimi/wherewasai/internal/session"
)

const sessionContents = "" +
	`{"type":"user","cwd":"/work/project","isSidechain":true,"timestamp":"2026-01-01T12:00:00.000Z","message":{"content":"ignored"}}` + "\n" +
	`{"type":"user","cwd":"/work/project","timestamp":"2026-01-01T10:01:00.000Z","message":{"content":[{"type":"image"},{"type":"text","text":"first\nprompt"},{"type":"text","text":"more"}]}}` + "\n" +
	`{"type":"assistant","timestamp":"2026-01-01T10:02:00.000Z","message":{"content":[{"type":"text","text":"answer"},{"type":"tool_use"}]}}` + "\n" +
	`{"type":"user","isMeta":true,"message":{"content":"ignored"}}` + "\n" +
	`{"type":"user","timestamp":"2026-01-01T10:03:00.000Z","message":{"content":[{"type":"tool_result","content":"ignored"}]}}` + "\n" +
	`{"type":"user","timestamp":"2026-01-01T10:04:00.000Z","message":{"content":"<system-reminder>x</system-reminder><command-message>x</command-message>\n<command-name>/review</command-name>\n<command-args>pr 12</command-args>"}}` + "\n" +
	`{"type":"file-history-snapshot","timestamp":"2026-01-01T13:00:00.000Z"}` + "\n" +
	`not json` + "\n" +
	`{"type":"user","message":{"content":"torn`

func writeFiles(t *testing.T, directory string, files map[string]string) {
	t.Helper()
	for name, contents := range files {
		path := filepath.Join(directory, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
	}
}

func userLine(cwd, timestamp, prompt string) string {
	return `{"type":"user","cwd":"` + cwd + `","timestamp":"` + timestamp + `","message":{"content":"` + prompt + `"}}` + "\n"
}

func makeUnreadable(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.Chmod(path, 0))
	if _, err := os.ReadFile(path); err == nil {
		t.Skip("file permissions are not enforced for this user")
	}
}

func TestLoadSessions(t *testing.T) {
	at := func(hour, minute int) time.Time { return time.Date(2026, 1, 1, hour, minute, 0, 0, time.UTC) }

	tests := []struct {
		name       string
		files      map[string]string
		unreadable string
		everyDir   bool
		want       []session.Session
	}{
		{
			name:  "parses prompts and last activity",
			files: map[string]string{"abc.jsonl": sessionContents},
			want: []session.Session{
				session.New("claude", "abc", at(10, 4), []string{"first prompt more", "/review pr 12"}),
			},
		},
		{
			// /work-project and /work/project share a project key.
			name: "skips sessions started in another directory",
			files: map[string]string{
				"mine.jsonl":  userLine("/work/project", "2026-01-01T10:00:00Z", "mine"),
				"other.jsonl": userLine("/work-project", "2026-01-01T11:00:00Z", "other"),
			},
			want: []session.Session{session.New("claude", "mine", at(10, 0), []string{"mine"})},
		},
		{
			name:     "empty directory matches every directory",
			everyDir: true,
			files: map[string]string{
				"mine.jsonl":  userLine("/work/project", "2026-01-01T10:00:00Z", "mine"),
				"other.jsonl": userLine("/work-project", "2026-01-01T11:00:00Z", "other"),
			},
			want: []session.Session{
				session.New("claude", "other", at(11, 0), []string{"other"}),
				session.New("claude", "mine", at(10, 0), []string{"mine"}),
			},
		},
		{
			name:  "keeps sessions that record no cwd",
			files: map[string]string{"legacy.jsonl": userLine("", "2026-01-01T09:00:00Z", "legacy")},
			want:  []session.Session{session.New("claude", "legacy", at(9, 0), []string{"legacy"})},
		},
		{
			name: "sorts newest first and ignores other files",
			files: map[string]string{
				"old.jsonl": userLine("/work/project", "2026-01-01T08:00:00Z", "old"),
				"new.jsonl": userLine("/work/project", "2026-01-01T09:00:00Z", "new"),
				"notes.txt": "ignored",
			},
			want: []session.Session{
				session.New("claude", "new", at(9, 0), []string{"new"}),
				session.New("claude", "old", at(8, 0), []string{"old"}),
			},
		},
		{
			name: "skips unreadable files",
			files: map[string]string{
				"good.jsonl":       userLine("/work/project", "2026-01-01T09:00:00Z", "good"),
				"unreadable.jsonl": userLine("/work/project", "2026-01-01T10:00:00Z", "unreadable"),
			},
			unreadable: "unreadable.jsonl",
			want:       []session.Session{session.New("claude", "good", at(9, 0), []string{"good"})},
		},
		{
			name: "missing directory has no sessions",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "project")
			writeFiles(t, directory, tt.files)
			if tt.unreadable != "" {
				makeUnreadable(t, filepath.Join(directory, tt.unreadable))
			}

			currentDir := "/work/project"
			if tt.everyDir {
				currentDir = ""
			}
			got, err := LoadSessions(directory, currentDir)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPreview(t *testing.T) {
	tests := []struct {
		name     string
		contents string
		id       string
		want     string
		wantErr  bool
	}{
		{
			name:     "prints main-thread turns without harness markup",
			contents: sessionContents,
			id:       "abc",
			want:     "## User\n\nfirst\nprompt\n\nmore\n\n## Assistant\n\nanswer\n\n## User\n\n/review \n pr 12\n\n",
		},
		{
			name:     "skips turns with no text",
			contents: `{"type":"assistant","message":{"content":[{"type":"tool_use"}]}}` + "\n",
			id:       "abc",
			want:     "",
		},
		{
			name:     "missing session",
			contents: sessionContents,
			id:       "missing",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			directory := t.TempDir()
			writeFiles(t, directory, map[string]string{"abc.jsonl": tt.contents})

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
	longDir := "/" + strings.Repeat("a", 250)
	prefix := "-" + strings.Repeat("a", 199)

	tests := []struct {
		name       string
		currentDir string
		files      map[string]string
		want       string
	}{
		{
			name:       "replaces non-alphanumeric characters",
			currentDir: "/Users/me/src/github.com/my_project",
			want:       "-Users-me-src-github-com-my-project",
		},
		{
			name:       "matches a hashed long key by prefix",
			currentDir: longDir,
			files:      map[string]string{prefix + "-abc123/.keep": ""},
			want:       prefix + "-abc123",
		},
		{
			name:       "picks the hashed directory holding this directory's sessions",
			currentDir: longDir,
			files: map[string]string{
				prefix + "-111/x.jsonl": userLine("/"+strings.Repeat("a", 260), "", "x"),
				prefix + "-222/y.jsonl": userLine(longDir, "", "y"),
			},
			want: prefix + "-222",
		},
		{
			name:       "falls back to the full key without a hashed directory",
			currentDir: longDir,
			want:       "-" + strings.Repeat("a", 250),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claudeHome := t.TempDir()
			t.Setenv("CLAUDE_CONFIG_DIR", claudeHome)
			projects := filepath.Join(claudeHome, "projects")
			writeFiles(t, projects, tt.files)

			got, err := Locate(tt.currentDir)
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(projects, tt.want), got)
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
		{name: "copies the transcript", id: "abc", want: sessionContents},
		{name: "missing session", id: "missing", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			directory := t.TempDir()
			writeFiles(t, directory, map[string]string{"abc.jsonl": sessionContents})

			var output bytes.Buffer
			err := Export(&output, directory, tt.id)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, output.String())
		})
	}
}
