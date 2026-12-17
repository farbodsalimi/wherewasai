package transcript

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestText(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "string content", content: `"plain"`, want: "plain"},
		{
			name:    "joins text blocks",
			content: `[{"type":"text","text":"a"},{"type":"image"},{"type":"text","text":"b"}]`,
			want:    "a\n\nb",
		},
		{name: "no text blocks", content: `[{"type":"tool_result","content":"x"}]`, want: ""},
		{name: "unexpected type", content: `42`, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, Text(json.RawMessage(tt.content)))
		})
	}
}

func TestEach(t *testing.T) {
	tests := []struct {
		name     string
		contents string
		missing  bool
		want     []int
		wantErr  error
	}{
		{name: "every line", contents: "{\"n\":1}\n{\"n\":2}\n", want: []int{1, 2}},
		{name: "skips malformed lines", contents: "{\"n\":1}\nbad\n{\"n\":2}\n", want: []int{1, 2}},
		{name: "skips a torn last line", contents: "{\"n\":1}\n{\"n\":", want: []int{1}},
		{name: "reads a last line without newline", contents: "{\"n\":1}", want: []int{1}},
		{name: "empty file", contents: ""},
		{name: "missing file", missing: true, wantErr: os.ErrNotExist},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "s.jsonl")
			if !tt.missing {
				require.NoError(t, os.WriteFile(path, []byte(tt.contents), 0o600))
			}

			var got []int
			err := Each(path, func(entry struct{ N int }) { got = append(got, entry.N) })
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFiles(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"a.jsonl", "b.txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(directory, name), nil, 0o600))
	}
	require.NoError(t, os.Mkdir(filepath.Join(directory, "c.jsonl"), 0o700))

	tests := []struct {
		name      string
		directory string
		want      []string
	}{
		{name: "only jsonl files", directory: directory, want: []string{filepath.Join(directory, "a.jsonl")}},
		{name: "missing directory", directory: filepath.Join(directory, "missing")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Files(tt.directory)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDirs(t *testing.T) {
	directory := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(directory, "a.jsonl"), nil, 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(directory, "b"), 0o700))

	tests := []struct {
		name      string
		directory string
		want      []string
	}{
		{name: "only directories", directory: directory, want: []string{filepath.Join(directory, "b")}},
		{name: "missing directory", directory: filepath.Join(directory, "missing")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Dirs(tt.directory)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCopy(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "a.jsonl")
	require.NoError(t, os.WriteFile(path, []byte("{}\n{\"torn"), 0o600))

	tests := []struct {
		name    string
		path    string
		want    string
		wantErr error
	}{
		{name: "copies the file verbatim", path: path, want: "{}\n{\"torn"},
		{name: "missing file", path: filepath.Join(directory, "missing.jsonl"), wantErr: os.ErrNotExist},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			err := Copy(&output, tt.path)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, output.String())
		})
	}
}

func TestSameDir(t *testing.T) {
	real := t.TempDir()
	real, err := filepath.EvalSymlinks(real)
	require.NoError(t, err)
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(real, link))

	tests := []struct {
		name     string
		recorded string
		want     bool
	}{
		{name: "same path", recorded: real, want: true},
		{name: "unclean path", recorded: real + "/./", want: true},
		{name: "symlink to current directory", recorded: link, want: true},
		{name: "different path", recorded: real + "_other", want: false},
		{name: "nothing recorded", recorded: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, SameDir(tt.recorded, real))
		})
	}
}

func TestWriteTurn(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "trims text", text: " hi ", want: "## User\n\nhi\n\n"},
		{name: "skips blank text", text: " \n ", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			WriteTurn(&output, "User", tt.text)
			assert.Equal(t, tt.want, output.String())
		})
	}
}

func TestReadAll(t *testing.T) {
	failed := errors.New("failed")

	tests := []struct {
		name   string
		count  int
		failAt int
	}{
		{name: "keeps path order and per-path errors", count: 50, failAt: 7},
		{name: "no paths", count: 0, failAt: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var paths []string
			for i := range tt.count {
				paths = append(paths, fmt.Sprint(i))
			}
			failPath := fmt.Sprint(tt.failAt)

			results := ReadAll(paths, func(path string) (string, error) {
				if path == failPath {
					return "", failed
				}
				return "read " + path, nil
			})

			require.Len(t, results, len(paths))
			for i, result := range results {
				if i == tt.failAt {
					assert.ErrorIs(t, result.Err, failed)
					continue
				}
				assert.NoError(t, result.Err)
				assert.Equal(t, "read "+paths[i], result.Value, "results keep path order")
			}
		})
	}
}
