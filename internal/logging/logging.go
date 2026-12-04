// Package logging configures log/slog to write JSON lines to a local, daily
// log file under %LOCALAPPDATA%\ScreenOps\logs. Nothing is sent anywhere.
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Dir returns the log directory (%LOCALAPPDATA%\ScreenOps\logs).
func Dir() (string, error) {
	base, err := os.UserCacheDir() // %LOCALAPPDATA% on Windows
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ScreenOps", "logs"), nil
}

// ParseLevel accepts debug|info|warn|error (case-insensitive).
func ParseLevel(s string) (slog.Level, error) {
	var l slog.Level
	err := l.UnmarshalText([]byte(strings.ToUpper(strings.TrimSpace(s))))
	if err != nil {
		return slog.LevelInfo, fmt.Errorf("invalid log level %q (use debug, info, warn or error)", s)
	}
	return l, nil
}

// Open creates the daily log file and returns a logger writing to it (and to
// extra, if not nil). The returned closer must be called on exit. If the file
// cannot be opened, the error is returned together with a logger that writes
// only to extra (or discards) — callers decide whether that is fatal.
func Open(component string, level slog.Level, extra io.Writer) (*slog.Logger, io.Closer, error) {
	opts := &slog.HandlerOptions{Level: level}
	dir, err := Dir()
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	var f *os.File
	if err == nil {
		name := filepath.Join(dir, "screenops-"+time.Now().Format("20060102")+".log")
		f, err = os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	}
	var w io.Writer
	switch {
	case f != nil && extra != nil:
		w = io.MultiWriter(f, extra)
	case f != nil:
		w = f
	case extra != nil:
		w = extra
	default:
		w = io.Discard
	}
	logger := slog.New(slog.NewJSONHandler(w, opts)).With("component", component, "pid", os.Getpid())
	var closer io.Closer = nopCloser{}
	if f != nil {
		closer = f
	}
	if err != nil {
		return logger, closer, fmt.Errorf("open log file: %w", err)
	}
	return logger, closer, nil
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }
