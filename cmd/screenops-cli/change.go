package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/jsonfile"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

// changeFlags are the flags of `set` and `apply`.
type changeFlags struct {
	enable, disable, primary bool
	mode                     string
	orientation              int
	position                 string
	file                     string
	timeout                  time.Duration
	dryRun                   bool
	discard                  bool
}

// parseMode accepts WxH or WxH@Hz (Hz may be fractional).
func parseMode(s string) (*display.Size, *float64, error) {
	res, hzPart, hasHz := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "@")
	w, h, ok := strings.Cut(res, "x")
	if !ok {
		return nil, nil, fmt.Errorf("mode %q: expected WxH or WxH@Hz", s)
	}
	wi, err1 := strconv.Atoi(w)
	hi, err2 := strconv.Atoi(h)
	if err1 != nil || err2 != nil || wi <= 0 || hi <= 0 {
		return nil, nil, fmt.Errorf("mode %q: invalid size", s)
	}
	size := &display.Size{Width: wi, Height: hi}
	if !hasHz {
		return size, nil, nil
	}
	hz, err := strconv.ParseFloat(strings.TrimSuffix(hzPart, "hz"), 64)
	if err != nil || hz <= 0 {
		return nil, nil, fmt.Errorf("mode %q: invalid refresh rate", s)
	}
	return size, &hz, nil
}

func parsePosition(s string) (*display.Point, error) {
	x, y, ok := strings.Cut(s, ",")
	xi, err1 := strconv.Atoi(strings.TrimSpace(x))
	yi, err2 := strconv.Atoi(strings.TrimSpace(y))
	if !ok || err1 != nil || err2 != nil {
		return nil, fmt.Errorf("position %q: expected X,Y", s)
	}
	return &display.Point{X: xi, Y: yi}, nil
}

// changeFromFlags builds the desired topology of `set <id>`.
func changeFromFlags(id string, f changeFlags) (display.DesiredTopology, error) {
	c := display.MonitorChange{ID: id, Primary: f.primary}
	switch {
	case f.enable && f.disable:
		return display.DesiredTopology{}, errors.New("--enable and --disable are mutually exclusive")
	case f.enable:
		v := true
		c.Enabled = &v
	case f.disable:
		v := false
		c.Enabled = &v
	}
	if f.mode != "" {
		size, hz, err := parseMode(f.mode)
		if err != nil {
			return display.DesiredTopology{}, err
		}
		c.Resolution, c.RefreshHz = size, hz
	}
	if f.orientation >= 0 {
		o := display.Orientation(f.orientation)
		c.Orientation = &o
	}
	if f.position != "" {
		p, err := parsePosition(f.position)
		if err != nil {
			return display.DesiredTopology{}, err
		}
		c.Position = p
	}
	if c.Enabled == nil && !c.Primary && c.Resolution == nil && c.RefreshHz == nil && c.Orientation == nil && c.Position == nil {
		return display.DesiredTopology{}, errors.New("nothing to change: pass --enable, --disable, --primary, --mode, --orientation or --position")
	}
	return display.DesiredTopology{SchemaVersion: display.SchemaVersion, Monitors: []display.MonitorChange{c}}, nil
}

func readDesiredFile(path string) (display.DesiredTopology, error) {
	data, err := jsonfile.ReadFile(path)
	if err != nil {
		return display.DesiredTopology{}, err
	}
	var d display.DesiredTopology
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return display.DesiredTopology{}, fmt.Errorf("%s: %w", path, err)
	}
	if d.SchemaVersion != display.SchemaVersion {
		return display.DesiredTopology{}, fmt.Errorf("%s: schemaVersion must be %d", path, display.SchemaVersion)
	}
	return d, nil
}

// errNotConfirmed: the change was rolled back (timeout, refusal or Ctrl+C).
var errNotConfirmed = errors.New("change not confirmed; previous configuration restored")

// runChange applies d and waits for confirmation in the terminal.
func runChange(ctx context.Context, stdin io.Reader, w io.Writer, a *recovery.Applier, d display.DesiredTopology, f changeFlags, asJSON bool) error {
	p, plan, err := a.Apply(ctx, d, recovery.Options{Timeout: f.timeout, DryRun: f.dryRun})
	if f.dryRun && err == nil {
		if asJSON {
			return writeJSON(w, plan)
		}
		fmt.Fprintln(w, "Dry run: Windows accepts this change (nothing was applied):")
		printChanges(w, plan)
		return nil
	}
	if err != nil {
		return err
	}

	fmt.Fprintln(w, "Applied:")
	printChanges(w, plan)
	fmt.Fprintln(w, "Keep these display settings? [Enter/y = keep, n = revert]")

	answers := make(chan string, 1)
	go func() {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && line == "" {
			return // no interactive input: wait for the timeout
		}
		answers <- strings.ToLower(strings.TrimSpace(line))
	}()
	interrupt := make(chan os.Signal, 1)
	// SIGTERM: on Windows Go delivers closing the console window, logoff and
	// shutdown as SIGTERM and the process gets a few seconds to exit, enough
	// to restore (~0.3 s measured). Closing the window is not a confirmation.
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupt)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	var res recovery.Result
	for done := false; !done; {
		fmt.Fprintf(w, "\rReverting in %2ds... ", max(0, int(time.Until(p.Deadline).Round(time.Second).Seconds())))
		select {
		case ans := <-answers:
			if ans == "" || ans == "y" || ans == "yes" || ans == "s" || ans == "sim" {
				res = p.Confirm()
			} else {
				res = p.Revert()
			}
			done = true
		case <-interrupt:
			res = p.Revert()
			done = true
		case res = <-p.Done():
			done = true
		case <-tick.C:
		}
	}
	fmt.Fprintln(w)
	if res.Err != nil {
		return res.Err
	}
	if res.Outcome != recovery.OutcomeConfirmed {
		return fmt.Errorf("%w (%s)", errNotConfirmed, res.Outcome)
	}
	fmt.Fprintln(w, "Kept and saved.")
	return nil
}

func printChanges(w io.Writer, plan display.Plan) {
	for _, c := range plan.Changes {
		fmt.Fprintln(w, "  -", c)
	}
}

func cmdRecover(ctx context.Context, w io.Writer, a *recovery.Applier, discard bool) error {
	if discard {
		rec, err := a.Interrupted()
		if err != nil {
			return err
		}
		if rec == nil {
			return recovery.ErrNothingToRecover
		}
		if err := a.Discard(); err != nil {
			return err
		}
		fmt.Fprintln(w, "Recovery snapshot discarded; the current configuration was left as is.")
		return nil
	}
	rec, err := a.Recover(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Restored the configuration saved at %s (before: %s).\n", rec.CreatedAt.Local().Format(time.DateTime), strings.Join(rec.Changes, "; "))
	return nil
}
