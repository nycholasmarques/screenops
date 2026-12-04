package main

import (
	"log/slog"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// watchUIThread checks every few seconds that the UI thread still runs
// queued work. The tray icon, menus and Quit all run there; when clicking
// the tray icon once did nothing and Quit did
// not end the app, a blocked UI thread was the most likely cause. If a check
// is not answered within stallAfter, every goroutine's stack is written to
// ui-hang-*.txt in the logs folder (once per run) so the cause can be found.
func watchUIThread(log *slog.Logger, q *quitter) {
	const every, stallAfter = 3 * time.Second, 5 * time.Second
	dumped := false
	for {
		time.Sleep(every)
		done := make(chan struct{})
		start := time.Now()
		application.InvokeAsync(func() { close(done) })
		select {
		case <-done:
			if d := time.Since(start); d > time.Second {
				log.Warn("UI thread slow", "took", d)
			}
		case <-time.After(stallAfter):
			if !dumped {
				dumped = true
				log.Error("UI thread blocked", "for", stallAfter, "stacks", q.dumpStacks("ui-hang"))
			}
			<-done
			log.Warn("UI thread running again", "after", time.Since(start))
		}
	}
}
