package transcript

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Files returns the .jsonl files in directory. A missing directory has none.
func Files(directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read sessions directory: %w", err)
	}
	var paths []string
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".jsonl" {
			paths = append(paths, filepath.Join(directory, entry.Name()))
		}
	}
	return paths, nil
}

// Each calls visit for every parseable line of a session file. Agents append
// to sessions while they run, so a torn or malformed line is skipped.
func Each[T any](path string, visit func(T)) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadBytes('\n')
		var entry T
		if len(line) > 0 && json.Unmarshal(line, &entry) == nil {
			visit(entry)
		}
		if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
	}
}

// Text returns the text of message content, which is either a string or a
// list of blocks. Text blocks are joined by blank lines; other blocks are
// dropped.
func Text(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}

	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, block := range blocks {
		if block.Type == "text" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// SameDir reports whether a recorded working directory is currentDir, which
// must already have its symlinks resolved.
func SameDir(recorded, currentDir string) bool {
	if recorded == "" {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(recorded); err == nil {
		recorded = resolved
	}
	return filepath.Clean(recorded) == filepath.Clean(currentDir)
}

// WriteTurn prints one conversation turn as markdown. Blank turns are skipped.
func WriteTurn(output io.Writer, role, text string) {
	if text = strings.TrimSpace(text); text != "" {
		fmt.Fprintf(output, "## %s\n\n%s\n\n", role, text)
	}
}
