//go:build windows

// Package windows implements display.Provider with the Windows CCD API
// (QueryDisplayConfig / DisplayConfigGetDeviceInfo), GDI monitor APIs and the
// EDID stored in the registry. This version is strictly read-only: no function
// in this package changes display settings.
package windows

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/edid"
	"github.com/nycholasmarques/screenops/internal/platform/windows/win32"
)

// maxQueryAttempts bounds retries when the topology changes between
// GetDisplayConfigBufferSizes and QueryDisplayConfig (ERROR_INSUFFICIENT_BUFFER).
const maxQueryAttempts = 5

// Provider is the Windows display.Provider.
type Provider struct {
	log *slog.Logger
}

// New returns a Windows provider. log may be nil.
func New(log *slog.Logger) *Provider {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Provider{log: log}
}

var _ display.Provider = (*Provider)(nil)

// queryConfig wraps the size/query pair with the documented retry on
// ERROR_INSUFFICIENT_BUFFER.
func queryConfig(flags uint32) ([]win32.DISPLAYCONFIG_PATH_INFO, []win32.DISPLAYCONFIG_MODE_INFO, error) {
	var lastErr error
	for attempt := 0; attempt < maxQueryAttempts; attempt++ {
		np, nm, err := win32.GetDisplayConfigBufferSizes(flags)
		if err != nil {
			return nil, nil, err
		}
		paths := make([]win32.DISPLAYCONFIG_PATH_INFO, np)
		modes := make([]win32.DISPLAYCONFIG_MODE_INFO, nm)
		paths, modes, err = win32.QueryDisplayConfig(flags, paths, modes)
		if err == nil {
			return paths, modes, nil
		}
		if !errors.Is(err, win32.ErrInsufficientBuffer) {
			return nil, nil, err
		}
		lastErr = err // topology changed between calls; retry
	}
	return nil, nil, fmt.Errorf("topology kept changing after %d attempts: %w", maxQueryAttempts, lastErr)
}

type targetKey struct {
	adapter win32.LUID
	id      uint32
}

// Monitors implements display.Provider.
func (p *Provider) Monitors(ctx context.Context) (display.Snapshot, error) {
	start := time.Now()
	snap := display.Snapshot{CapturedAt: start.UTC()}
	if err := ctx.Err(); err != nil {
		return snap, err
	}

	paths, modes, err := queryConfig(win32.QDC_ALL_PATHS)
	if err != nil {
		return snap, fmt.Errorf("query display topology: %w", err)
	}

	// Group paths by target. With QDC_ALL_PATHS each target appears once per
	// possible source; keep the active path if there is one.
	type entry struct {
		key    targetKey
		path   win32.DISPLAYCONFIG_PATH_INFO
		active bool
	}
	var order []targetKey
	byTarget := map[targetKey]*entry{}
	for _, path := range paths {
		if path.TargetInfo.TargetAvailable == 0 {
			continue // nothing connected to this target
		}
		k := targetKey{path.TargetInfo.AdapterID, path.TargetInfo.ID}
		active := path.Flags&win32.DISPLAYCONFIG_PATH_ACTIVE != 0
		e, ok := byTarget[k]
		if !ok {
			byTarget[k] = &entry{key: k, path: path, active: active}
			order = append(order, k)
			continue
		}
		if active && !e.active {
			e.path, e.active = path, true
		}
	}

	gdi := gdiMonitors(p.log)
	adapterNames := map[win32.LUID]string{}

	for _, k := range order {
		e := byTarget[k]
		m := p.buildMonitor(e.path, e.active, modes, gdi, adapterNames, &snap.Warnings)
		snap.Monitors = append(snap.Monitors, m)
	}

	if n := countPrimary(snap.Monitors); n != 1 && countActive(snap.Monitors) > 0 {
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("expected exactly one primary monitor, found %d", n))
	}
	p.log.Debug("display snapshot", "monitors", len(snap.Monitors), "paths", len(paths), "modes", len(modes), "duration", time.Since(start))
	return snap, nil
}

func (p *Provider) buildMonitor(path win32.DISPLAYCONFIG_PATH_INFO, active bool, modes []win32.DISPLAYCONFIG_MODE_INFO, gdi map[string]gdiInfo, adapterNames map[win32.LUID]string, warnings *[]string) display.Monitor {
	ti := path.TargetInfo
	m := display.Monitor{
		State:      display.StateDetectedDisabled,
		Connection: outputTechnologyName(ti.OutputTechnology),
		Volatile: display.Volatile{
			AdapterLUID: luidString(ti.AdapterID),
			SourceID:    path.SourceInfo.ID,
			TargetID:    ti.ID,
		},
	}
	m.Identity.ConnectorInstance = 0

	// Target name, device path and EDID ids (CCD).
	tn, err := win32.GetTargetName(ti.AdapterID, ti.ID)
	if err != nil {
		m.Note("name", err.Error())
		m.Note("identity.devicePath", err.Error())
	} else {
		m.Name = win32.UTF16ToString(tn.MonitorFriendlyDeviceName[:])
		m.Identity.DevicePath = win32.UTF16ToString(tn.MonitorDevicePath[:])
		m.Identity.ConnectorInstance = tn.ConnectorInstance
		if tn.Flags&win32.TargetNameFlagEdidIdsValid != 0 {
			m.Identity.ManufacturerID = edid.DecodePNPID(swap16(tn.EdidManufactureID))
			m.Identity.ProductCode = fmt.Sprintf("%04X", tn.EdidProductCodeID)
		}
	}

	// Adapter device path (cached per LUID).
	if name, ok := adapterNames[ti.AdapterID]; ok {
		m.Identity.AdapterDevicePath = name
	} else if an, err := win32.GetAdapterName(ti.AdapterID); err == nil {
		name = win32.UTF16ToString(an.AdapterDevicePath[:])
		adapterNames[ti.AdapterID] = name
		m.Identity.AdapterDevicePath = name
	} else {
		m.Note("identity.adapterDevicePath", err.Error())
	}

	// Native (preferred) resolution.
	if pm, err := win32.GetTargetPreferredMode(ti.AdapterID, ti.ID); err == nil && pm.Width > 0 {
		m.NativeResolution = &display.Size{Width: int(pm.Width), Height: int(pm.Height)}
	} else if err != nil {
		m.Note("nativeResolution", err.Error())
	}

	// EDID from the registry: serial number, EDID name, physical size.
	p.applyEDID(&m)

	if !active {
		const reason = "monitor is connected but not part of the desktop"
		for _, f := range []string{"bounds", "resolution", "refresh", "orientation", "workArea"} {
			m.Note(f, reason)
		}
		m.Note("availableModes", "Windows only lists modes for monitors attached to the desktop (GDI source required)")
		return m
	}

	m.State = display.StateActive

	// Refresh rate and orientation come from the path's target info.
	rr := display.Rational{Numerator: ti.RefreshRate.Numerator, Denominator: ti.RefreshRate.Denominator}
	if rr.Denominator != 0 {
		m.Refresh = &rr
		m.RefreshHz = rr.Hz()
	} else {
		m.Note("refresh", "driver reported refresh rate 0/0")
	}
	if o, ok := rotationDegrees(ti.Rotation); ok {
		orientation := display.Orientation(o)
		m.Orientation = &orientation
	} else {
		m.Note("orientation", fmt.Sprintf("unknown DISPLAYCONFIG_ROTATION value %d", ti.Rotation))
	}

	// Position and desktop size come from the source mode.
	if idx := path.SourceInfo.ModeInfoIdx; idx != win32.DISPLAYCONFIG_PATH_MODE_IDX_INVALID && int(idx) < len(modes) &&
		modes[idx].InfoType == win32.DISPLAYCONFIG_MODE_INFO_TYPE_SOURCE {
		sm := modes[idx].SourceMode()
		// Observed on real hardware: the source mode keeps the
		// unrotated size (3440x1440 for a portrait ultrawide) while the desktop
		// rectangle is rotated (1440x3440). Resolution keeps the mode as Windows
		// Settings shows it; Bounds is the rotated desktop rectangle.
		m.Resolution = &display.Size{Width: int(sm.Width), Height: int(sm.Height)}
		w, h := int(sm.Width), int(sm.Height)
		if m.Orientation != nil && m.Orientation.Portrait() {
			w, h = h, w
		}
		m.Bounds = &display.Rect{X: int(sm.Position.X), Y: int(sm.Position.Y), Width: w, Height: h}
		m.Primary = sm.Position.X == 0 && sm.Position.Y == 0
	} else {
		m.Note("bounds", "active path has no source mode entry")
		m.Note("resolution", "active path has no source mode entry")
	}

	// GDI device name (\\.\DISPLAYn) links CCD to GDI (modes, work area).
	sn, err := win32.GetSourceName(path.SourceInfo.AdapterID, path.SourceInfo.ID)
	if err != nil {
		m.Note("gdiDeviceName", err.Error())
		m.Note("availableModes", "GDI device name unavailable")
		m.Note("workArea", "GDI device name unavailable")
		return m
	}
	m.GDIDeviceName = win32.UTF16ToString(sn.ViewGdiDeviceName[:])

	if g, ok := gdi[m.GDIDeviceName]; ok {
		wa := g.work
		m.WorkArea = &wa
		if g.primary != m.Primary {
			*warnings = append(*warnings, fmt.Sprintf("%s: primary flag differs between CCD (%v) and GDI (%v)", m.GDIDeviceName, m.Primary, g.primary))
		}
		if m.Bounds != nil && *m.Bounds != g.monitor {
			*warnings = append(*warnings, fmt.Sprintf("%s: desktop rectangle differs between CCD %+v and GDI %+v", m.GDIDeviceName, *m.Bounds, g.monitor))
		}
	} else {
		m.Note("workArea", "monitor not returned by EnumDisplayMonitors")
	}

	m.AvailableModes = enumModes(m.GDIDeviceName)
	// EnumDisplaySettingsExW reports modes in the current orientation (1440x3440
	// for a portrait ultrawide, observed on real hardware) while CCD source modes
	// and Windows Settings use the unrotated size. Normalize to unrotated so
	// Resolution and AvailableModes share one convention.
	if m.Orientation != nil && m.Orientation.Portrait() {
		for i := range m.AvailableModes {
			md := &m.AvailableModes[i]
			md.Width, md.Height = md.Height, md.Width
		}
	}
	if len(m.AvailableModes) == 0 {
		m.Note("availableModes", "EnumDisplaySettingsExW returned no modes")
	}
	return m
}

func (p *Provider) applyEDID(m *display.Monitor) {
	if m.Identity.DevicePath == "" {
		m.Note("identity.serial", "no monitor device path")
		return
	}
	instance, raw, err := readEDID(m.Identity.DevicePath)
	if instance != "" {
		m.Identity.DeviceInstance = instance
	}
	if err != nil {
		m.Note("identity.serial", "EDID not readable: "+err.Error())
		return
	}
	info, err := edid.Parse(raw)
	if err != nil {
		m.Note("identity.serial", "EDID invalid: "+err.Error())
		return
	}
	m.Identity.EDIDAvailable = true
	if !info.ChecksumValid {
		p.log.Warn("EDID checksum mismatch", "device", m.Identity.DevicePath)
	}
	if m.Identity.ManufacturerID == "" {
		m.Identity.ManufacturerID = info.ManufacturerID
	} else if m.Identity.ManufacturerID != info.ManufacturerID {
		p.log.Warn("manufacturer id differs between CCD and EDID", "ccd", m.Identity.ManufacturerID, "edid", info.ManufacturerID)
	}
	if m.Identity.ProductCode == "" {
		m.Identity.ProductCode = fmt.Sprintf("%04X", info.ProductCode)
	}
	m.Identity.SerialNumber = info.SerialNumber
	m.Identity.SerialString = info.SerialString
	m.Identity.EDIDName = info.Name
	m.Identity.ManufactureYear = info.Year
	if m.Name == "" {
		m.Name = info.Name
	}
	if info.WidthCM > 0 && info.HeightCM > 0 {
		d := math.Hypot(float64(info.WidthCM), float64(info.HeightCM)) / 2.54
		m.DiagonalInches = math.Round(d*10) / 10
	}
	if m.NativeResolution == nil && info.PreferredWidth > 0 {
		m.NativeResolution = &display.Size{Width: info.PreferredWidth, Height: info.PreferredHeight}
	}
	if info.SerialString == "" && !edid.PlausibleSerial(info.SerialNumber) {
		m.Note("identity.serial", "monitor does not report a usable serial number in its EDID")
	}
}

// enumModes lists distinct (width, height, refresh) modes, keeping the
// highest color depth, sorted from largest to smallest.
func enumModes(gdiName string) []display.Mode {
	type k struct{ w, h, hz int }
	best := map[k]display.Mode{}
	for i := uint32(0); ; i++ {
		dm, ok, err := win32.EnumDisplaySettingsEx(gdiName, i, 0)
		if err != nil || !ok {
			break
		}
		key := k{int(dm.PelsWidth), int(dm.PelsHeight), int(dm.DisplayFrequency)}
		if cur, exists := best[key]; !exists || int(dm.BitsPerPel) > cur.BitsPerPixel {
			best[key] = display.Mode{Width: key.w, Height: key.h, RefreshHz: key.hz, BitsPerPixel: int(dm.BitsPerPel)}
		}
		if i > 10000 { // defensive bound against a misbehaving driver
			break
		}
	}
	out := make([]display.Mode, 0, len(best))
	for _, m := range best {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Width*a.Height != b.Width*b.Height {
			return a.Width*a.Height > b.Width*b.Height
		}
		if a.Width != b.Width {
			return a.Width > b.Width
		}
		return a.RefreshHz > b.RefreshHz
	})
	return out
}

type gdiInfo struct {
	monitor display.Rect
	work    display.Rect
	primary bool
}

func gdiMonitors(log *slog.Logger) map[string]gdiInfo {
	out := map[string]gdiInfo{}
	list, err := win32.EnumMonitors()
	if err != nil {
		log.Warn("EnumDisplayMonitors failed", "err", err)
		return out
	}
	for _, mi := range list {
		out[win32.UTF16ToString(mi.Info.SzDevice[:])] = gdiInfo{
			monitor: rectOf(mi.Info.RcMonitor),
			work:    rectOf(mi.Info.RcWork),
			primary: mi.Info.DwFlags&win32.MONITORINFOF_PRIMARY != 0,
		}
	}
	return out
}

func countPrimary(ms []display.Monitor) int {
	n := 0
	for _, m := range ms {
		if m.Primary {
			n++
		}
	}
	return n
}

func countActive(ms []display.Monitor) int {
	n := 0
	for _, m := range ms {
		if m.State == display.StateActive {
			n++
		}
	}
	return n
}
