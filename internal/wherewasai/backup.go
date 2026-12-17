package wherewasai

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// manifestEntry describes one session in a backup's manifest.json.
type manifestEntry struct {
	Provider string    `json:"provider"`
	ID       string    `json:"id"`
	Updated  time.Time `json:"updated"`
	Prompt   string    `json:"prompt"`
	File     string    `json:"file"`
}

// Backup writes the sessions for the current directory, or every session
// when all is set, to a new zip file at path. Each session is stored as
// <provider>/<id>.jsonl next to a manifest.json listing them.
func Backup(output io.Writer, path string, all bool) (err error) {
	currentDir, sessions, providers, err := loadSessions(all)
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Fprintf(output, "No sessions found for %s\n", currentDir)
		return nil
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create backup: %w", err)
	}
	defer func() {
		if closeErr := file.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("write backup: %w", closeErr)
		}
		if err != nil {
			os.Remove(path)
		}
	}()

	archive := zip.NewWriter(file)
	manifest := make([]manifestEntry, 0, len(sessions))
	for _, session := range sessions {
		// Export to memory first so a failed session leaves no partial entry.
		var contents bytes.Buffer
		if err := providers[session.Provider].export(&contents, session.ID); err != nil {
			fmt.Fprintf(os.Stderr, "wherewasai: skipping %s session %s: %v\n", session.Provider, session.ID, err)
			continue
		}
		name := session.Provider + "/" + filepath.Base(session.ID) + ".jsonl"
		if err := writeEntry(archive, name, session.Modified, contents.Bytes()); err != nil {
			return err
		}
		manifest = append(manifest, manifestEntry{
			Provider: session.Provider,
			ID:       session.ID,
			Updated:  session.Modified,
			Prompt:   session.Prompt,
			File:     name,
		})
	}
	if len(manifest) == 0 {
		return errors.New("no sessions could be exported")
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}
	if err := writeEntry(archive, "manifest.json", time.Now(), append(data, '\n')); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return fmt.Errorf("write backup: %w", err)
	}

	fmt.Fprintf(output, "Backed up %d sessions for %s to %s\n", len(manifest), currentDir, path)
	return nil
}

func writeEntry(archive *zip.Writer, name string, modified time.Time, data []byte) error {
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified})
	if err != nil {
		return fmt.Errorf("write backup: %w", err)
	}
	if _, err := entry.Write(data); err != nil {
		return fmt.Errorf("write backup: %w", err)
	}
	return nil
}
