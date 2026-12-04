// Package jsonfile reads and writes the small local JSON files of ScreenOps:
// deterministic output, atomic replacement and a .bak copy of the previous
// version. It is OS-neutral.
package jsonfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrNotExist is returned by Read when the file does not exist.
var ErrNotExist = fs.ErrNotExist

// MaxSize is the largest file ReadFile accepts. ScreenOps files are a few
// KiB; the limit keeps a wrong or hostile file (an import, a --file) from
// being loaded into memory whole.
const MaxSize = 8 << 20

// ErrTooLarge is returned for a file larger than MaxSize.
var ErrTooLarge = errors.New("file is too large")

// ReadFile is os.ReadFile with the MaxSize limit.
func ReadFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxSize {
		return nil, fmt.Errorf("%w: %s is larger than %d MiB", ErrTooLarge, path, MaxSize>>20)
	}
	return data, nil
}

// Marshal encodes v deterministically: struct field order, sorted map keys,
// 2-space indent, trailing newline, no HTML escaping.
func Marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Write replaces path with v. The previous content, if any, is first copied
// to path+".bak". Both files are written to a temp file in the same
// directory, flushed and renamed over the target (os.Rename uses MoveFileEx
// with MOVEFILE_REPLACE_EXISTING on Windows), so a crash leaves either the
// old or the new file, never a partial one.
func Write(path string, v any) error {
	data, err := Marshal(v)
	if err != nil {
		return fmt.Errorf("encode %s: %w", filepath.Base(path), err)
	}
	return WriteBytes(path, data)
}

// WriteBytes is Write for already-encoded content.
func WriteBytes(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create directory for %s: %w", filepath.Base(path), err)
	}
	old, err := os.ReadFile(path)
	switch {
	case err == nil:
		if !bytes.Equal(old, data) {
			if err := replace(path+".bak", old); err != nil {
				return fmt.Errorf("back up %s: %w", filepath.Base(path), err)
			}
		}
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("read %s before replacing it: %w", filepath.Base(path), err)
	}
	if err := replace(path, data); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	return nil
}

func replace(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Read decodes path into v. Unknown fields are ignored (forward compatible).
// A missing file returns an error matching ErrNotExist; invalid JSON returns
// an error naming the file.
func Read(path string, v any) error {
	data, err := ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	return nil
}

// Remove deletes path and its .bak; a missing file is not an error.
func Remove(path string) error {
	for _, p := range []string{path, path + ".bak"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
