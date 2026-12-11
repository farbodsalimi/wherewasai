package transcript

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestText(t *testing.T) {
	tests := map[string]string{
		`"plain"`: "plain",
		`[{"type":"text","text":"a"},{"type":"image"},{"type":"text","text":"b"}]`: "a\n\nb",
		`[{"type":"tool_result","content":"x"}]`:                                   "",
		`42`:                                                                       "",
	}
	for content, want := range tests {
		if got := Text(json.RawMessage(content)); got != want {
			t.Errorf("Text(%s) = %q, want %q", content, got, want)
		}
	}
}

func TestEach(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, []byte("{\"n\":1}\nbad\n{\"n\":2}\n{\"n\":"), 0o600); err != nil {
		t.Fatal(err)
	}
	var got []int
	err := Each(path, func(entry struct{ N int }) { got = append(got, entry.N) })
	if err != nil || !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("Each() = %v, %v", got, err)
	}
}

func TestFiles(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"a.jsonl", "b.txt"} {
		if err := os.WriteFile(filepath.Join(directory, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(directory, "c.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := Files(directory)
	if err != nil || !slices.Equal(got, []string{filepath.Join(directory, "a.jsonl")}) {
		t.Fatalf("Files() = %v, %v", got, err)
	}
	if got, err := Files(filepath.Join(directory, "missing")); err != nil || got != nil {
		t.Fatalf("Files(missing) = %v, %v", got, err)
	}
}

func TestWriteTurn(t *testing.T) {
	var output bytes.Buffer
	WriteTurn(&output, "User", "  ")
	WriteTurn(&output, "User", " hi ")
	if want := "## User\n\nhi\n\n"; output.String() != want {
		t.Fatalf("WriteTurn() = %q, want %q", output.String(), want)
	}
}
