package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/nycholasmarques/screenops/internal/ddc"
	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/platform"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

// ddcTimeout bounds the whole read: each capabilities request "can take
// several seconds" (Microsoft docs), one per physical monitor.
const ddcTimeout = 60 * time.Second

// ddcEntry is one physical monitor in "ddc list": the DDC/CI reading, the
// ScreenOps monitor it belongs to (matched through the GDI device name of the
// same moment) and the parsed capabilities.
type ddcEntry struct {
	MonitorID    string            `json:"monitorId,omitempty"`
	Name         string            `json:"name,omitempty"`
	Connection   string            `json:"connection,omitempty"`
	Reading      ddc.Reading       `json:"reading"`
	Parsed       *ddc.Capabilities `json:"parsed,omitempty"`
	ParseError   string            `json:"parseError,omitempty"`
	MatchWarning string            `json:"matchWarning,omitempty"`
}

// ddcEnv is what the ddc commands need.
type ddcEnv struct {
	w        io.Writer
	in       *bufio.Reader
	mgr      *display.Manager
	log      *slog.Logger
	lockPath string
	opt      options
	yes      bool
	// allowUndeclared: send a 0x60 value the monitor does not declare
	// (experimental; some firmwares switch with values they do not list).
	allowUndeclared bool
}

const ddcUsage = "usage: screenops-cli ddc list [--json] | ddc set-input <monitor> <value> [--yes] [--allow-undeclared]"

// errDDCCancelled: the user did not confirm; nothing was sent to the monitor.
var errDDCCancelled = errors.New("input switch cancelled; nothing was sent to the monitor")

// cmdDDC runs "ddc list" (read-only) and "ddc set-input".
func cmdDDC(env ddcEnv, args []string) error {
	switch {
	case len(args) == 0 || (len(args) == 1 && args[0] == "list"):
		return cmdDDCList(env.w, env.mgr, env.opt)
	case args[0] == "set-input" && len(args) == 3:
		return cmdDDCSetInput(env, args[1], args[2])
	}
	return fmt.Errorf("%w: %s", errUsage, ddcUsage)
}

func cmdDDCList(w io.Writer, mgr *display.Manager, opt options) error {
	ctx, cancel := context.WithTimeout(context.Background(), ddcTimeout)
	defer cancel()
	snap, snapErr := mgr.Snapshot(ctx)
	readings, err := platform.ReadDDC(ctx)
	if err != nil && len(readings) == 0 {
		return err
	}
	entries := ddcEntries(snap, readings)
	if snapErr != nil {
		for i := range entries {
			entries[i].MatchWarning = "monitor list unavailable: " + snapErr.Error()
		}
	}
	if opt.json {
		if jerr := writeJSON(w, entries); jerr != nil {
			return jerr
		}
		return err
	}
	printDDC(w, entries)
	return err
}

func ddcEntries(snap display.Snapshot, readings []ddc.Reading) []ddcEntry {
	out := make([]ddcEntry, 0, len(readings))
	for _, r := range readings {
		e := ddcEntry{Reading: r}
		var match []display.Monitor
		for _, m := range snap.Monitors {
			if m.GDIDeviceName != "" && strings.EqualFold(m.GDIDeviceName, r.GDIDeviceName) {
				match = append(match, m)
			}
		}
		switch len(match) {
		case 1:
			e.MonitorID, e.Name, e.Connection = match[0].ID, match[0].Name, match[0].Connection
		case 0:
			e.MatchWarning = "no monitor of the current list uses " + r.GDIDeviceName
		default:
			// Cloned (duplicated) monitors share one desktop source; DDC/CI
			// cannot tell which is which here, so ScreenOps does not guess.
			ids := make([]string, len(match))
			for i, m := range match {
				ids[i] = m.ID
			}
			e.MatchWarning = r.GDIDeviceName + " is shared by " + strings.Join(ids, ", ") + " (duplicated display); not matched"
		}
		if r.CapabilitiesErr == "" {
			c, perr := ddc.ParseCapabilities(r.Capabilities)
			if perr != nil {
				e.ParseError = perr.Error()
			} else {
				e.Parsed = &c
			}
		}
		out = append(out, e)
	}
	return out
}

func printDDC(w io.Writer, entries []ddcEntry) {
	if len(entries) == 0 {
		fmt.Fprintln(w, "No active monitor answered. DDC/CI reaches only monitors attached to the desktop.")
		return
	}
	for i, e := range entries {
		if i > 0 {
			fmt.Fprintln(w)
		}
		r := e.Reading
		title := orDash(e.Name)
		if e.MonitorID != "" {
			title += fmt.Sprintf("  (%s, %s)", e.MonitorID, orDash(e.Connection))
		}
		fmt.Fprintf(w, "%s — %s\n", r.GDIDeviceName, title)
		if e.MatchWarning != "" {
			fmt.Fprintln(w, "  warning:", e.MatchWarning)
		}
		fmt.Fprintf(w, "  Physical monitor:  %s\n", orDash(r.Description))
		switch {
		case r.CapabilitiesErr != "":
			fmt.Fprintf(w, "  Capabilities:      failed after %s: %s\n", ms(r.CapabilitiesTime), r.CapabilitiesErr)
		case e.ParseError != "":
			fmt.Fprintf(w, "  Capabilities:      read in %s, not understood: %s\n", ms(r.CapabilitiesTime), e.ParseError)
		default:
			retry := ""
			if r.CapabilitiesAttempts > 1 {
				retry = fmt.Sprintf(" (attempt %d)", r.CapabilitiesAttempts)
			}
			fmt.Fprintf(w, "  Capabilities:      read in %s%s — model %s, MCCS %s\n", ms(r.CapabilitiesTime), retry, orDash(e.Parsed.Model), orDash(e.Parsed.MCCSVer))
			fmt.Fprintf(w, "  Input source (60): %s\n", declared(e.Parsed))
		}
		switch {
		case r.InputErr != "":
			fmt.Fprintf(w, "  Current input:     failed after %s: %s\n", ms(r.InputTime), r.InputErr)
		case r.Input == nil:
			fmt.Fprintln(w, "  Current input:     not read")
		default:
			fmt.Fprintf(w, "  Current input:     %s (raw 0x%04X, read in %s)\n", inputValue(uint8(*r.Input&0xFF)), *r.Input, ms(r.InputTime))
		}
		if r.Capabilities != "" {
			fmt.Fprintf(w, "  Raw capabilities:  %s\n", r.Capabilities)
		}
	}
	fmt.Fprintln(w, "\nNames in brackets are the MCCS standard's; firmwares do not always follow it, so they are unconfirmed.")
}

func declared(c *ddc.Capabilities) string {
	switch {
	case !c.HasInputSource:
		return "not listed — input switching is probably not supported"
	case len(c.InputValues) == 0:
		return "listed, without values"
	}
	vals := make([]string, len(c.InputValues))
	for i, v := range c.InputValues {
		vals[i] = inputValue(v)
	}
	return "values " + strings.Join(vals, ", ")
}

func inputValue(v uint8) string {
	if n := ddc.MCCSInputName(v); n != "" {
		return fmt.Sprintf("0x%02X [%s]", v, n)
	}
	return fmt.Sprintf("0x%02X", v)
}

func ms(d time.Duration) string { return d.Round(time.Millisecond).String() }

// parseInputValue reads a VCP 0x60 value written in hex ("11", "0x11").
// MCCS names are not accepted: they are unconfirmed for a given monitor.
func parseInputValue(s string) (uint8, error) {
	v, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(s), "0x"), 16, 8)
	if err != nil || v == 0 {
		hint := ""
		if strings.ContainsAny(s, "oO") {
			hint = " (zero, not the letter O)"
		}
		return 0, fmt.Errorf("%w: input value %q must be a hex byte from \"ddc list\", e.g. 0x11 or 0F%s", errUsage, s, hint)
	}
	return uint8(v), nil
}

// cmdDDCSetInput switches one monitor's input. It CHANGES the
// monitor: only a value the monitor declares, after the user retypes it (or
// --yes), under the apply lock so no display change runs at the same time.
func cmdDDCSetInput(env ddcEnv, query, raw string) error {
	value, err := parseInputValue(raw)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), ddcTimeout)
	defer cancel()
	m, err := env.mgr.Find(ctx, query)
	if err != nil {
		return err
	}
	if m.State != display.StateActive || m.GDIDeviceName == "" {
		return fmt.Errorf("%w: %s is not on the desktop; DDC/CI reaches only active monitors", display.ErrInvalidChange, m.ID)
	}
	readings, err := platform.ReadDDC(ctx)
	if err != nil {
		return err
	}
	var r *ddc.Reading
	for i := range readings {
		if strings.EqualFold(readings[i].GDIDeviceName, m.GDIDeviceName) {
			if r != nil {
				return fmt.Errorf("%w: %s drives several physical monitors (duplicated display); ScreenOps does not guess", display.ErrInvalidChange, m.GDIDeviceName)
			}
			r = &readings[i]
		}
	}
	if r == nil {
		return fmt.Errorf("no DDC/CI answer from %s (%s)", m.ID, m.GDIDeviceName)
	}
	if r.CapabilitiesErr != "" {
		return fmt.Errorf("capabilities of %s unavailable: %s", m.ID, r.CapabilitiesErr)
	}
	caps, err := ddc.ParseCapabilities(r.Capabilities)
	if err != nil {
		return err
	}
	undeclared, err := ddc.CheckInput(caps, value, env.allowUndeclared)
	if err != nil {
		hint := ""
		if errors.Is(err, ddc.ErrUndeclared) || errors.Is(err, ddc.ErrNoInputValues) {
			hint = " (--allow-undeclared sends it anyway, experimental)"
		}
		return fmt.Errorf("%w: %w%s", display.ErrInvalidChange, err, hint)
	}
	if r.Input != nil && uint8(*r.Input&0xFF) == value {
		fmt.Fprintf(env.w, "%s is already on input %s; nothing sent.\n", orDash(m.Name), inputValue(value))
		return nil
	}
	cur := "unknown"
	if r.Input != nil {
		cur = inputValue(uint8(*r.Input & 0xFF))
	}
	fmt.Fprintf(env.w, "Switch %s (%s) from input %s to %s.\n", orDash(m.Name), m.ID, cur, inputValue(value))
	fmt.Fprintln(env.w, "If that input belongs to another device, this monitor may stop showing the PC and stop answering it:")
	fmt.Fprintln(env.w, "come back with the monitor's own buttons or the other device. Windows may move your windows to the other monitors.")
	if undeclared {
		fmt.Fprintf(env.w, "WARNING: the monitor does NOT declare %s for input source. Experimental: it may ignore it or behave unexpectedly.\n", inputValue(value))
	}
	if !env.yes {
		fmt.Fprintf(env.w, "Type %02X to send the command, anything else to cancel: ", value)
		line, _ := env.in.ReadString('\n')
		got, perr := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(line)), "0x"), 16, 8)
		if perr != nil || uint8(got) != value {
			return errDDCCancelled
		}
	}
	release, err := platform.AcquireApplyLock(env.lockPath)
	if err != nil {
		if errors.Is(err, platform.ErrLocked) {
			return fmt.Errorf("%w: a display change is in progress; try again after it", recovery.ErrBusy)
		}
		return err
	}
	defer func() {
		if err := release(); err != nil {
			env.log.Warn("release apply lock", "err", err)
		}
	}()
	env.log.Info("ddc input switch: sending", "monitor", m.ID, "device", m.GDIDeviceName, "from", cur, "to", value, "undeclared", undeclared)
	sw, err := platform.SetDDCInput(ctx, m.GDIDeviceName, value, env.allowUndeclared)
	env.log.Info("ddc input switch: done", "monitor", m.ID, "result", sw, "err", errString(err))
	if err != nil {
		return err
	}
	if env.opt.json {
		return writeJSON(env.w, sw)
	}
	fmt.Fprintf(env.w, "Sent in %s.\n", ms(sw.SetTime))
	switch {
	case sw.After != nil && uint8(*sw.After&0xFF) == value:
		fmt.Fprintf(env.w, "The monitor reports input %s after %s.\n", inputValue(value), ms(sw.AfterTime))
	case sw.After != nil:
		fmt.Fprintf(env.w, "After %s the monitor still reports %s (raw 0x%04X). It may have refused the value or not finished switching.\n", ms(sw.AfterTime), inputValue(uint8(*sw.After&0xFF)), *sw.After)
	default:
		fmt.Fprintf(env.w, "After %s the monitor no longer answers (%s). Expected if it now shows another device.\n", ms(sw.AfterTime), sw.AfterErr)
	}
	fmt.Fprintln(env.w, "Tell ScreenOps' developer what the monitor shows now.")
	return nil
}

// lockPath is the cross-process apply lock; "" if the recovery
// folder is unknown, which makes AcquireApplyLock fail instead of skipping it.
func lockPath() string {
	dir, err := recovery.DefaultDir()
	if err != nil {
		return ""
	}
	return recovery.Store{Dir: dir}.LockPath()
}
