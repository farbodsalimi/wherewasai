package pi

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const sessionContents = "" +
	`{"type":"session","version":3,"id":"abc","timestamp":"2026-01-01T10:00:00.000Z","cwd":"/work/project"}` + "\n" +
	`{"type":"model_change","timestamp":"2026-01-01T12:00:00.000Z"}` + "\n" +
	`{"type":"message","timestamp":"2026-01-01T10:01:00.000Z","message":{"role":"user","content":"first\nprompt"}}` + "\n" +
	`{"type":"message","timestamp":"2026-01-01T10:02:00.000Z","message":{"role":"assistant","content":[{"type":"text","text":"answer"}]}}` + "\n" +
	`{"type":"message","timestamp":"2026-01-01T10:03:00.000Z","message":{"role":"toolResult","content":"ignored"}}` + "\n" +
	`{"type":"message","timestamp":"2026-01-01T10:04:00.000Z","message":{"role":"user","content":[{"type":"image"},{"type":"text","text":"second"},{"type":"text","text":"part"}]}}` + "\n" +
	`{"type":"message","message":{"role":"user","content":"torn`

func writeSession(t *testing.T, directory, name, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSessions(t *testing.T) {
	directory := t.TempDir()
	writeSession(t, directory, "2026-01-01T10-00-00-000Z_abc.jsonl", sessionContents)
	writeSession(t, directory, "2026-01-01T09-00-00-000Z_other.jsonl",
		`{"type":"session","id":"other","timestamp":"2026-01-01T09:00:00.000Z","cwd":"/elsewhere"}`+"\n")
	writeSession(t, directory, "notes.txt", "ignored")

	sessions, err := LoadSessions(directory, "/work/project")
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("LoadSessions() returned %d sessions, want 1", len(sessions))
	}
	got := sessions[0]
	if got.ID != "abc" || got.Provider != "pi" || got.Prompt != "first prompt" {
		t.Fatalf("LoadSessions() = %+v", got)
	}
	if want := []string{"first prompt", "second part"}; !slices.Equal(got.Prompts, want) {
		t.Fatalf("Prompts = %q, want %q", got.Prompts, want)
	}
	if want := time.Date(2026, 1, 1, 10, 4, 0, 0, time.UTC); !got.Modified.Equal(want) {
		t.Fatalf("Modified = %v, want %v", got.Modified, want)
	}
}

func TestPreview(t *testing.T) {
	directory := t.TempDir()
	writeSession(t, directory, "2026-01-01T10-00-00-000Z_abc.jsonl", sessionContents)

	var output bytes.Buffer
	if err := Preview(&output, directory, "abc"); err != nil {
		t.Fatal(err)
	}
	want := "## User\n\nfirst\nprompt\n\n## Assistant\n\nanswer\n\n## User\n\nsecond\n\npart\n\n"
	if output.String() != want {
		t.Fatalf("Preview() = %q, want %q", output.String(), want)
	}
}

func TestLocate(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("PI_CODING_AGENT_DIR", agentDir)
	t.Setenv("PI_CODING_AGENT_SESSION_DIR", "")

	got, err := Locate("/Users/me/my:project")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(agentDir, "sessions", "--Users-me-my-project--"); got != want {
		t.Fatalf("Locate() = %q, want %q", got, want)
	}

	writeSession(t, agentDir, "settings.json", `{"sessionDir":"/custom/sessions"}`)
	if got, err := Locate("/work"); err != nil || got != "/custom/sessions" {
		t.Fatalf("Locate() with settings = %q, %v", got, err)
	}

	t.Setenv("PI_CODING_AGENT_SESSION_DIR", "~/env-sessions")
	got, err = Locate("/work")
	if err != nil || !strings.HasSuffix(got, "/env-sessions") || strings.HasPrefix(got, "~") {
		t.Fatalf("Locate() with env = %q, %v", got, err)
	}
}
