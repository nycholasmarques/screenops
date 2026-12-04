//go:build windows

package windows

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	xwindows "golang.org/x/sys/windows"

	"github.com/nycholasmarques/screenops/internal/ddc"
	"github.com/nycholasmarques/screenops/internal/platform/windows/win32"
)

// ReadDDC reads, over DDC/CI, the capabilities string and the current input
// source (VCP 0x60) of every physical monitor attached to the desktop.
// Read-only: nothing is sent to the monitors but MCCS requests that read.
//
// Inactive monitors have no HMONITOR and are not reached. The I²C calls
// cannot be cancelled: when ctx ends first, ReadDDC returns ctx's error and
// the reads finish in the background.
func ReadDDC(ctx context.Context) ([]ddc.Reading, error) {
	type result struct {
		r   []ddc.Reading
		err error
	}
	done := make(chan result, 1)
	go func() {
		r, err := readDDC("")
		done <- result{r, err}
	}()
	select {
	case res := <-done:
		return res.r, res.err
	case <-ctx.Done():
		return nil, fmt.Errorf("DDC/CI read: %w", ctx.Err())
	}
}

// ReadDDCDevice is ReadDDC for the one desktop device gdiDeviceName. It fails
// when the device is not active or drives several physical monitors.
func ReadDDCDevice(ctx context.Context, gdiDeviceName string) (ddc.Reading, error) {
	type result struct {
		r   []ddc.Reading
		err error
	}
	done := make(chan result, 1)
	go func() {
		r, err := readDDC(gdiDeviceName)
		done <- result{r, err}
	}()
	select {
	case res := <-done:
		switch {
		case res.err != nil:
			return ddc.Reading{}, res.err
		case len(res.r) == 0:
			return ddc.Reading{}, fmt.Errorf("no active monitor uses %s", gdiDeviceName)
		case len(res.r) > 1:
			return ddc.Reading{}, fmt.Errorf("%s drives %d physical monitors (duplicated display); ScreenOps does not guess", gdiDeviceName, len(res.r))
		}
		return res.r[0], nil
	case <-ctx.Done():
		return ddc.Reading{}, fmt.Errorf("DDC/CI read: %w", ctx.Err())
	}
}

// ddcMu serializes all DDC/CI traffic of the process. A read abandoned by
// its context keeps running in the background (the I²C calls cannot be
// cancelled); without this a new read would talk to the monitor at the same
// time and both could get corrupted replies (seen on real monitors).
var ddcMu sync.Mutex

// readDDC reads every active monitor, or only device when it is not "".
func readDDC(device string) ([]ddc.Reading, error) {
	ddcMu.Lock()
	defer ddcMu.Unlock()
	mons, err := win32.EnumMonitors()
	if err != nil {
		return nil, err
	}
	var out []ddc.Reading
	for _, m := range mons {
		dev := win32.UTF16ToString(m.Info.SzDevice[:])
		if device != "" && !strings.EqualFold(dev, device) {
			continue
		}
		pms, err := win32.PhysicalMonitors(m.Handle)
		if err != nil {
			// The monitor stays in the report with the reason (no silent skip).
			out = append(out, ddc.Reading{GDIDeviceName: dev, CapabilitiesErr: err.Error(), InputErr: err.Error()})
			continue
		}
		for _, pm := range pms {
			out = append(out, readOne(dev, pm))
		}
		if err := win32.DestroyPhysicalMonitors(pms); err != nil {
			return out, err
		}
	}
	return out, nil
}

func readOne(dev string, pm win32.PHYSICAL_MONITOR) ddc.Reading {
	r := ddc.Reading{GDIDeviceName: dev, Description: win32.UTF16ToString(pm.Description[:])}
	start := time.Now()
	caps, attempts, err := capabilities(pm.Handle)
	r.CapabilitiesTime = time.Since(start)
	r.CapabilitiesAttempts = attempts
	if err != nil {
		r.CapabilitiesErr = err.Error()
	} else {
		r.Capabilities = caps
	}
	start = time.Now()
	cur, maxV, err := win32.GetVCPFeature(pm.Handle, ddc.VCPInputSource)
	r.InputTime = time.Since(start)
	if err != nil {
		r.InputErr = err.Error()
	} else {
		r.Input, r.InputMax = &cur, maxV
	}
	return r
}

// SetDDCInput CHANGES the input source (VCP 0x60) of the monitor on the
// desktop device gdiDeviceName (\\.\DISPLAYn) to value. Before sending it
// re-reads the capabilities and refuses a value the monitor does not declare
// (ddc.CheckInput; allowUndeclared is experimental), and refuses a device with several physical monitors.
// After sending it reads 0x60 back for a few seconds until it shows value; a
// monitor that switched to another device may stop answering, which is
// reported in the result, not as an error.
func SetDDCInput(ctx context.Context, gdiDeviceName string, value uint8, allowUndeclared bool) (ddc.Switch, error) {
	type result struct {
		s   ddc.Switch
		err error
	}
	done := make(chan result, 1)
	go func() {
		s, err := setDDCInput(gdiDeviceName, value, allowUndeclared)
		done <- result{s, err}
	}()
	select {
	case res := <-done:
		return res.s, res.err
	case <-ctx.Done():
		// The I²C call cannot be cancelled; it may still complete.
		return ddc.Switch{}, fmt.Errorf("DDC/CI input switch: %w (the command may still reach the monitor)", ctx.Err())
	}
}

// Read-back after a switch: monitors take a moment to change input.
const (
	switchReadEvery = time.Second
	switchReadFor   = 6 * time.Second
)

// ReadDDCInput reads only the current input source (VCP 0x60) of the one
// monitor on gdiDeviceName: one short request (~40 ms), no capabilities.
func ReadDDCInput(ctx context.Context, gdiDeviceName string) (uint32, error) {
	type result struct {
		v   uint32
		err error
	}
	done := make(chan result, 1)
	go func() {
		ddcMu.Lock()
		defer ddcMu.Unlock()
		var v uint32
		err := withPhysicalMonitor(gdiDeviceName, func(h xwindows.Handle) error {
			var err error
			v, _, err = win32.GetVCPFeature(h, ddc.VCPInputSource)
			return err
		})
		done <- result{v, err}
	}()
	select {
	case res := <-done:
		return res.v, res.err
	case <-ctx.Done():
		return 0, fmt.Errorf("DDC/CI read: %w", ctx.Err())
	}
}

// withPhysicalMonitor calls f with the handle of the one physical monitor on
// the desktop device dev; a device with several (duplicated display) fails.
func withPhysicalMonitor(dev string, f func(h xwindows.Handle) error) error {
	mons, err := win32.EnumMonitors()
	if err != nil {
		return err
	}
	var hmon uintptr
	for _, m := range mons {
		if strings.EqualFold(win32.UTF16ToString(m.Info.SzDevice[:]), dev) {
			hmon = m.Handle
		}
	}
	if hmon == 0 {
		return fmt.Errorf("no active monitor uses %s", dev)
	}
	pms, err := win32.PhysicalMonitors(hmon)
	if err != nil {
		return err
	}
	defer func() { _ = win32.DestroyPhysicalMonitors(pms) }()
	if len(pms) != 1 {
		return fmt.Errorf("%s has %d physical monitors (duplicated display?); ScreenOps does not guess which one to use", dev, len(pms))
	}
	return f(pms[0].Handle)
}

func setDDCInput(dev string, value uint8, allowUndeclared bool) (ddc.Switch, error) {
	ddcMu.Lock()
	defer ddcMu.Unlock()
	sw := ddc.Switch{GDIDeviceName: dev, Target: value}
	err := withPhysicalMonitor(dev, func(h xwindows.Handle) error {
		return switchInput(h, &sw, value, allowUndeclared)
	})
	return sw, err
}

func switchInput(h xwindows.Handle, sw *ddc.Switch, value uint8, allowUndeclared bool) error {
	capsStr, _, err := capabilities(h)
	if err != nil {
		return err
	}
	caps, err := ddc.ParseCapabilities(capsStr)
	if err != nil {
		return err
	}
	if _, err := ddc.CheckInput(caps, value, allowUndeclared); err != nil {
		return err
	}
	before, _, err := win32.GetVCPFeature(h, ddc.VCPInputSource)
	if err != nil {
		return err
	}
	sw.Before = before
	start := time.Now()
	if err := win32.SetVCPFeature(h, ddc.VCPInputSource, uint32(value)); err != nil {
		return err
	}
	sw.SetTime = time.Since(start)
	for {
		time.Sleep(switchReadEvery)
		cur, _, err := win32.GetVCPFeature(h, ddc.VCPInputSource)
		sw.AfterTime = time.Since(start)
		if err != nil {
			sw.After, sw.AfterErr = nil, err.Error()
		} else {
			sw.After, sw.AfterErr = &cur, ""
			if uint8(cur&0xFF) == value {
				return nil
			}
		}
		if sw.AfterTime >= switchReadFor {
			return nil
		}
	}
}

// capsAttempts: the capabilities reply is long and travels over I²C; on one
// tested monitor it failed once with a checksum error while the short 0x60
// read worked. Each failure is retried, all are reported.
const capsAttempts = 3

// capabilities reads the capabilities string, retrying a failed read. The
// error of the last attempt is returned; attempts is how many were made.
func capabilities(h xwindows.Handle) (caps string, attempts int, err error) {
	for attempts = 1; ; attempts++ {
		caps, err = win32.CapabilitiesString(h)
		if err == nil {
			// A reply garbled on the bus can pass the transport checks
			// (seen right after an input switch): retry it too.
			if _, perr := ddc.ParseCapabilities(caps); perr != nil {
				err = perr
			}
		}
		if err == nil || attempts == capsAttempts {
			if err != nil {
				err = fmt.Errorf("%w (%d attempts)", err, attempts)
			}
			return caps, attempts, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}
