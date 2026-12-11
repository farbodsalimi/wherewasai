package claude

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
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

func writeSession(t *testing.T, directory, name, contents string) {
	t.Helper()
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSessions(t *testing.T) {
	directory := t.TempDir()
	writeSession(t, directory, "abc.jsonl", sessionContents)
	// /work-project and /work/project share a project key.
	writeSession(t, directory, "other.jsonl",
		`{"type":"user","cwd":"/work-project","message":{"content":"elsewhere"}}`+"\n")
	writeSession(t, directory, "notes.txt", "ignored")

	sessions, err := LoadSessions(directory, "/work/project")
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("LoadSessions() returned %d sessions, want 1", len(sessions))
	}
	got := sessions[0]
	if got.ID != "abc" || got.Provider != "claude" || got.Prompt != "first prompt more" {
		t.Fatalf("LoadSessions() = %+v", got)
	}
	if want := []string{"first prompt more", "/review pr 12"}; !slices.Equal(got.Prompts, want) {
		t.Fatalf("Prompts = %q, want %q", got.Prompts, want)
	}
	if want := time.Date(2026, 1, 1, 10, 4, 0, 0, time.UTC); !got.Modified.Equal(want) {
		t.Fatalf("Modified = %v, want %v", got.Modified, want)
	}
}

func TestLoadSessionsMatchesCwd(t *testing.T) {
	directory := t.TempDir()
	currentDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(currentDir); err == nil {
		currentDir = resolved
	}
	sessions := map[string]string{
		// my-app and my_app share a project key; only the cwd tells them apart.
		"mine":   `{"type":"user","cwd":` + strconv.Quote(currentDir) + `,"message":{"content":"mine"}}`,
		"other":  `{"type":"user","cwd":` + strconv.Quote(currentDir+"_other") + `,"message":{"content":"other"}}`,
		"legacy": `{"type":"user","message":{"content":"legacy"}}`,
	}
	for id, line := range sessions {
		writeSession(t, directory, id+".jsonl", line+"\n")
	}

	found, err := LoadSessions(directory, currentDir)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, s := range found {
		ids = append(ids, s.ID)
	}
	slices.Sort(ids)
	want := []string{"legacy", "mine"}
	if !slices.Equal(ids, want) {
		t.Fatalf("LoadSessions() IDs = %q, want %q", ids, want)
	}
}

func TestPreview(t *testing.T) {
	directory := t.TempDir()
	writeSession(t, directory, "abc.jsonl", sessionContents)

	var output bytes.Buffer
	if err := Preview(&output, directory, "abc"); err != nil {
		t.Fatal(err)
	}
	want := "## User\n\nfirst\nprompt\n\nmore\n\n## Assistant\n\nanswer\n\n## User\n\n/review \n pr 12\n\n"
	if output.String() != want {
		t.Fatalf("Preview() = %q, want %q", output.String(), want)
	}
}

func TestLocate(t *testing.T) {
	claudeHome := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claudeHome)

	got, err := Locate("/Users/me/src/github.com/my_project")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(claudeHome, "projects", "-Users-me-src-github-com-my-project")
	if got != want {
		t.Fatalf("Locate() = %q, want %q", got, want)
	}
}

func TestLocateLongPath(t *testing.T) {
	claudeHome := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claudeHome)

	currentDir := "/" + strings.Repeat("a", 250)
	hashed := filepath.Join(claudeHome, "projects", "-"+strings.Repeat("a", 199)+"-abc123")
	if err := os.MkdirAll(hashed, 0o700); err != nil {
		t.Fatal(err)
	}

	got, err := Locate(currentDir)
	if err != nil {
		t.Fatal(err)
	}
	if got != hashed {
		t.Fatalf("Locate() = %q, want %q", got, hashed)
	}
}

func TestLocateLongPathAmbiguous(t *testing.T) {
	claudeHome := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claudeHome)

	currentDir := "/" + strings.Repeat("a", 250)
	prefix := filepath.Join(claudeHome, "projects", "-"+strings.Repeat("a", 199))
	writeSession(t, prefix+"-111", "x.jsonl", `{"type":"user","cwd":"/`+strings.Repeat("a", 260)+`","message":{"content":"x"}}`+"\n")
	writeSession(t, prefix+"-222", "y.jsonl", `{"type":"user","cwd":"`+currentDir+`","message":{"content":"y"}}`+"\n")

	got, err := Locate(currentDir)
	if err != nil {
		t.Fatal(err)
	}
	if want := prefix + "-222"; got != want {
		t.Fatalf("Locate() = %q, want %q", got, want)
	}
}
