// Package recovery implements the safe apply pipeline: apply
// lock, persisted recovery snapshot, verification, confirmation timeout and
// rollback. It is OS-neutral; the platform supplies a display.Changer and a
// cross-process lock.
package recovery

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/jsonfile"
)

// RecordSchemaVersion versions pending.json.
const RecordSchemaVersion = 1

// Record is the content of pending.json: everything needed to roll back an
// unconfirmed change even if the process that applied it died.
type Record struct {
	SchemaVersion int       `json:"schemaVersion"`
	CreatedAt     time.Time `json:"createdAt"`
	PID           int       `json:"pid"`
	Program       string    `json:"program"`
	Changes       []string  `json:"changes"`
	// Items are Changes as data for the GUI; absent in files written before v1.1.
	Items  []display.Change     `json:"items,omitempty"`
	Native display.NativeConfig `json:"native"`
}

// Store reads and writes the recovery directory.
type Store struct{ Dir string }

// DefaultDir is %APPDATA%\ScreenOps\recovery on Windows (os.UserConfigDir).
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ScreenOps", "recovery"), nil
}

func (s Store) pendingPath() string { return filepath.Join(s.Dir, "pending.json") }

// LockPath is the file used for the cross-process apply lock.
func (s Store) LockPath() string { return filepath.Join(s.Dir, "apply.lock") }

// Save writes pending.json atomically: temp file in the same directory,
// fsync, then rename over the old file. On Windows os.Rename uses MoveFileEx
// with MOVEFILE_REPLACE_EXISTING; durability comes from the fsync before it.
func (s Store) Save(r Record) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return fmt.Errorf("create recovery directory: %w", err)
	}
	r.SchemaVersion = RecordSchemaVersion
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.Dir, "pending-*.tmp")
	if err != nil {
		return fmt.Errorf("write recovery snapshot: %w", err)
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write recovery snapshot: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("flush recovery snapshot: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write recovery snapshot: %w", err)
	}
	if err := os.Rename(tmp.Name(), s.pendingPath()); err != nil {
		return fmt.Errorf("commit recovery snapshot: %w", err)
	}
	return nil
}

// Load returns the pending record, or nil if there is none.
func (s Store) Load() (*Record, error) {
	data, err := jsonfile.ReadFile(s.pendingPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read recovery snapshot: %w", err)
	}
	var r Record
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("recovery snapshot %s is corrupt: %w", s.pendingPath(), err)
	}
	if r.SchemaVersion != RecordSchemaVersion {
		return nil, fmt.Errorf("recovery snapshot has schema version %d, expected %d", r.SchemaVersion, RecordSchemaVersion)
	}
	return &r, nil
}

// Clear removes pending.json (no error if it does not exist).
func (s Store) Clear() error {
	err := os.Remove(s.pendingPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
