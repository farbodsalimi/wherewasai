package claude

import (
	"os"
	"path/filepath"
	"slices"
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

	prompts, err := userPrompts(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"first prompt", "/review pr 12", "last"}
	if !slices.Equal(prompts, want) {
		t.Fatalf("userPrompts() = %q, want %q", prompts, want)
	}
}
