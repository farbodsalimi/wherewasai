package claude

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestUserPrompts(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "session.jsonl")
	contents := "" +
		`{"type":"user","isSidechain":true,"message":{"content":"ignored"}}` + "\n" +
		`{"type":"assistant","message":{"content":"ignored"}}` + "\n" +
		`{"type":"user","message":{"content":[{"type":"text","text":"first\nprompt"}]}}` + "\n" +
		`{"type":"user","isMeta":true,"message":{"content":"ignored"}}` + "\n" +
		`{"type":"user","message":{"content":[{"type":"tool_result","content":"ignored"}]}}` + "\n" +
		`{"type":"user","message":{"content":"<command-message>x</command-message>\n<command-name>/review</command-name>\n<command-args>pr 12</command-args>"}}` + "\n" +
		`not json` + "\n" +
		`{"type":"user","message":{"content":"last"}}` + "\n" +
		`{"type":"user","message":{"content":"torn`
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	prompts, _, err := readSession(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"first prompt", "/review pr 12", "last"}
	if !slices.Equal(prompts, want) {
		t.Fatalf("readSession() = %q, want %q", prompts, want)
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
		if err := os.WriteFile(filepath.Join(directory, id+".jsonl"), []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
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
