package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/nycholasmarques/screenops/internal/logging"
	"github.com/nycholasmarques/screenops/services"
)

// quitArg makes a launch quit the running instance (see main).
const quitArg = "--quit"

// quitTimeout is how long Quit may take before the process is ended anyway.
const quitTimeout = 5 * time.Second

// quitter ends the app from the tray or the window's close button.
//
// Tray → Quit once left the app running without a known cause. Quit
// therefore logs each step and, if the process
// is still alive after quitTimeout, writes every goroutine's stack to a file
// in the logs folder (the evidence needed to fix the hang), reverts an
// unconfirmed change and exits. This is logged as an error, never silent.
type quitter struct {
	app      *application.App
	log      *slog.Logger
	changes  *services.ChangeService
	inputs   *services.InputService
	quitting *atomic.Bool
}

func (q *quitter) quit(source string) {
	if !q.quitting.CompareAndSwap(false, true) {
		return
	}
	q.log.Info("quit requested", "from", source)
	time.AfterFunc(quitTimeout, q.force)
	go q.app.Quit() // never from the UI thread's own call stack
}

func (q *quitter) force() {
	path := q.dumpStacks("quit-hang")
	q.log.Error("app did not exit after Quit; ending the process", "after", quitTimeout, "stacks", path)
	if err := q.changes.ServiceShutdown(); err != nil {
		q.log.Error("reverting the unconfirmed change failed; use screenops-cli recover", "err", err)
	}
	if err := q.inputs.ServiceShutdown(); err != nil {
		q.log.Error("switching a tested input back failed", "err", err)
	}
	os.Exit(1)
}

// dumpStacks writes all goroutine stacks next to the logs and returns the
// file path (or the reason it could not).
func (q *quitter) dumpStacks(prefix string) string {
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]
	dir, err := logging.Dir()
	if err != nil {
		return fmt.Sprintf("logs folder unavailable: %v", err)
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.txt", prefix, time.Now().Format("20060102-150405")))
	if err := os.WriteFile(path, buf, 0o600); err != nil {
		return fmt.Sprintf("could not write %s: %v", path, err)
	}
	return path
}
