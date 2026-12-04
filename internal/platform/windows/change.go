//go:build windows

package windows

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"unsafe"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/platform/windows/win32"
)

// This file implements display.Changer with SetDisplayConfig (see
// docs/architecture.md for the apply sequence); only internal/recovery calls it.

var _ display.Changer = (*Provider)(nil)

const nativePlatform = "windows-ccd"

// nativeMagic versions the serialized CCD arrays in the recovery file.
var nativeMagic = [8]byte{'S', 'O', 'C', 'C', 'D', 'v', '0', '1'}

// Capture implements display.Changer: the active paths and their modes,
// exactly as QueryDisplayConfig(QDC_ONLY_ACTIVE_PATHS) returns them.
func (p *Provider) Capture(ctx context.Context) (display.NativeConfig, error) {
	if err := ctx.Err(); err != nil {
		return display.NativeConfig{}, err
	}
	paths, modes, err := queryConfig(win32.QDC_ONLY_ACTIVE_PATHS)
	if err != nil {
		return display.NativeConfig{}, fmt.Errorf("capture display configuration: %w", err)
	}
	return display.NativeConfig{Platform: nativePlatform, Data: encodeConfig(paths, modes)}, nil
}

// Validate implements display.Changer (SDC_VALIDATE, nothing is applied).
func (p *Provider) Validate(ctx context.Context, plan display.Plan) error {
	paths, modes, err := p.build(ctx, plan)
	if err != nil {
		return err
	}
	if err := win32.ValidateDisplayConfig(paths, modes); err != nil {
		return fmt.Errorf("windows rejected the configuration: %w", err)
	}
	return nil
}

// Apply implements display.Changer (temporary apply, not saved).
func (p *Provider) Apply(ctx context.Context, plan display.Plan) error {
	paths, modes, err := p.build(ctx, plan)
	if err != nil {
		return err
	}
	p.log.Info("SetDisplayConfig apply", "paths", len(paths), "modes", len(modes), "changes", plan.Summary())
	return win32.ApplyDisplayConfig(paths, modes, false)
}

// Restore implements display.Changer.
func (p *Provider) Restore(ctx context.Context, c display.NativeConfig) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.Platform != nativePlatform {
		return fmt.Errorf("recovery data is for %q, not %q", c.Platform, nativePlatform)
	}
	paths, modes, err := decodeConfig(c.Data)
	if err != nil {
		return err
	}
	p.log.Info("SetDisplayConfig restore", "paths", len(paths), "modes", len(modes))
	if err := win32.ApplyDisplayConfig(paths, modes, false); err != nil {
		if missingAdapter(paths) {
			return fmt.Errorf("restore failed: the graphics adapter IDs in the snapshot no longer exist (adapter IDs change after a reboot or driver reset); use Win+P or Windows Settings: %w", err)
		}
		return fmt.Errorf("restore failed: %w", err)
	}
	return nil
}

// Persist implements display.Changer: re-applies the configuration in effect
// with SDC_SAVE_TO_DATABASE so Windows keeps it after a reboot.
func (p *Provider) Persist(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	paths, modes, err := queryConfig(win32.QDC_ONLY_ACTIVE_PATHS)
	if err != nil {
		return fmt.Errorf("persist: %w", err)
	}
	return win32.ApplyDisplayConfig(paths, modes, true)
}

// build converts a plan into the arrays SetDisplayConfig expects: one active
// path per enabled monitor (primary first) and only the modes they reference.
func (p *Provider) build(ctx context.Context, plan display.Plan) ([]win32.DISPLAYCONFIG_PATH_INFO, []win32.DISPLAYCONFIG_MODE_INFO, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	all, allModes, err := queryConfig(win32.QDC_ALL_PATHS)
	if err != nil {
		return nil, nil, fmt.Errorf("query display topology: %w", err)
	}
	return buildConfig(plan, all, allModes)
}

type sourceKey struct {
	adapter win32.LUID
	id      uint32
}

func buildConfig(plan display.Plan, all []win32.DISPLAYCONFIG_PATH_INFO, allModes []win32.DISPLAYCONFIG_MODE_INFO) ([]win32.DISPLAYCONFIG_PATH_INFO, []win32.DISPLAYCONFIG_MODE_INFO, error) {
	enabled := plan.Enabled()
	chosen := make([]int, len(enabled)) // index into all
	used := map[sourceKey]bool{}

	matches := func(t display.TargetState, pa win32.DISPLAYCONFIG_PATH_INFO) bool {
		return pa.TargetInfo.TargetAvailable != 0 && pa.TargetInfo.ID == t.Volatile.TargetID &&
			luidString(pa.TargetInfo.AdapterID) == t.Volatile.AdapterLUID
	}

	// Pass 1: monitors that are active now keep their active path (and source).
	for i, t := range enabled {
		chosen[i] = -1
		found := false
		for j, pa := range all {
			if !matches(t, pa) {
				continue
			}
			found = true
			if pa.Flags&win32.DISPLAYCONFIG_PATH_ACTIVE != 0 {
				chosen[i] = j
				used[sourceKey{pa.SourceInfo.AdapterID, pa.SourceInfo.ID}] = true
				break
			}
		}
		if !found {
			return nil, nil, fmt.Errorf("%w: %s is no longer connected", display.ErrTopologyChanged, t.Name)
		}
		if t.WasEnabled && chosen[i] < 0 {
			return nil, nil, fmt.Errorf("%w: %s is no longer active", display.ErrTopologyChanged, t.Name)
		}
	}
	// Pass 2: monitors being enabled get a path whose source is free.
	for i, t := range enabled {
		if chosen[i] >= 0 {
			continue
		}
		for j, pa := range all {
			k := sourceKey{pa.SourceInfo.AdapterID, pa.SourceInfo.ID}
			if matches(t, pa) && !used[k] {
				chosen[i] = j
				used[k] = true
				break
			}
		}
		if chosen[i] < 0 {
			return nil, nil, fmt.Errorf("%w: no free display source for %s (the graphics adapter may support fewer simultaneous displays)", display.ErrInvalidChange, t.Name)
		}
	}

	paths := make([]win32.DISPLAYCONFIG_PATH_INFO, 0, len(enabled))
	var modes []win32.DISPLAYCONFIG_MODE_INFO
	for i, t := range enabled {
		pa := all[chosen[i]]
		wasActive := pa.Flags&win32.DISPLAYCONFIG_PATH_ACTIVE != 0
		pa.Flags |= win32.DISPLAYCONFIG_PATH_ACTIVE

		// Source mode: desktop size (unrotated, as observed — see provider.go) and position.
		sm := win32.DISPLAYCONFIG_SOURCE_MODE{PixelFormat: win32.DISPLAYCONFIG_PIXELFORMAT_32BPP}
		if idx := pa.SourceInfo.ModeInfoIdx; wasActive && validMode(idx, allModes, win32.DISPLAYCONFIG_MODE_INFO_TYPE_SOURCE) {
			sm = allModes[idx].SourceMode()
		}
		sm.Width, sm.Height = uint32(t.Resolution.Width), uint32(t.Resolution.Height)
		sm.Position = win32.POINTL{X: int32(t.Position.X), Y: int32(t.Position.Y)}
		var src win32.DISPLAYCONFIG_MODE_INFO
		src.ID, src.AdapterID = pa.SourceInfo.ID, pa.SourceInfo.AdapterID
		src.SetSourceMode(sm)
		pa.SourceInfo.ModeInfoIdx = uint32(len(modes))
		modes = append(modes, src)

		// Target mode: keep the current signal timing unless the mode changes;
		// otherwise let Windows pick the timing for the requested source mode.
		if idx := pa.TargetInfo.ModeInfoIdx; wasActive && !t.ModeChanged && validMode(idx, allModes, win32.DISPLAYCONFIG_MODE_INFO_TYPE_TARGET) {
			pa.TargetInfo.ModeInfoIdx = uint32(len(modes))
			modes = append(modes, allModes[idx])
		} else {
			pa.TargetInfo.ModeInfoIdx = win32.DISPLAYCONFIG_PATH_MODE_IDX_INVALID
			pa.TargetInfo.RefreshRate, pa.TargetInfo.ScanLineOrdering = pathTiming(t.Refresh, pa.TargetInfo.ScanLineOrdering)
		}
		pa.TargetInfo.Rotation = rotationValue(t.Orientation)
		paths = append(paths, pa)
	}
	return paths, modes, nil
}

// pathTiming returns the refreshRate and scanLineOrdering of a path that has no
// target mode. DISPLAYCONFIG_PATH_TARGET_INFO (wingdi.h, Microsoft Learn): a
// 0/0 refresh rate lets Windows choose, and then scanLineOrdering must be
// DISPLAYCONFIG_SCANLINE_ORDERING_UNSPECIFIED or SetDisplayConfig fails. The
// opposite case is not documented, but SDC_VALIDATE returns
// ERROR_INVALID_PARAMETER for a refresh rate with UNSPECIFIED ordering, which
// is what an inactive path reports; such a path gets PROGRESSIVE.
func pathTiming(refresh *display.Rational, current uint32) (win32.DISPLAYCONFIG_RATIONAL, uint32) {
	if refresh == nil {
		return win32.DISPLAYCONFIG_RATIONAL{}, win32.DISPLAYCONFIG_SCANLINE_ORDERING_UNSPECIFIED
	}
	if current == win32.DISPLAYCONFIG_SCANLINE_ORDERING_UNSPECIFIED {
		current = win32.DISPLAYCONFIG_SCANLINE_ORDERING_PROGRESSIVE
	}
	return win32.DISPLAYCONFIG_RATIONAL{Numerator: refresh.Numerator, Denominator: refresh.Denominator}, current
}

func validMode(idx uint32, modes []win32.DISPLAYCONFIG_MODE_INFO, typ uint32) bool {
	return idx != win32.DISPLAYCONFIG_PATH_MODE_IDX_INVALID && int(idx) < len(modes) && modes[idx].InfoType == typ
}

func rotationValue(o display.Orientation) uint32 {
	switch o {
	case 90:
		return win32.DISPLAYCONFIG_ROTATION_ROTATE90
	case 180:
		return win32.DISPLAYCONFIG_ROTATION_ROTATE180
	case 270:
		return win32.DISPLAYCONFIG_ROTATION_ROTATE270
	default:
		return win32.DISPLAYCONFIG_ROTATION_IDENTITY
	}
}

// missingAdapter reports whether any adapter LUID in paths is absent now.
func missingAdapter(paths []win32.DISPLAYCONFIG_PATH_INFO) bool {
	now, _, err := queryConfig(win32.QDC_ALL_PATHS)
	if err != nil {
		return false
	}
	present := map[win32.LUID]bool{}
	for _, pa := range now {
		present[pa.SourceInfo.AdapterID] = true
		present[pa.TargetInfo.AdapterID] = true
	}
	for _, pa := range paths {
		if !present[pa.SourceInfo.AdapterID] || !present[pa.TargetInfo.AdapterID] {
			return true
		}
	}
	return false
}

// encodeConfig serializes the arrays byte-for-byte (sizes are fixed by the
// layout tests: path 72 bytes, mode 64 bytes on amd64).
func encodeConfig(paths []win32.DISPLAYCONFIG_PATH_INFO, modes []win32.DISPLAYCONFIG_MODE_INFO) []byte {
	var buf bytes.Buffer
	buf.Write(nativeMagic[:])
	_ = binary.Write(&buf, binary.LittleEndian, [4]uint32{
		uint32(unsafe.Sizeof(win32.DISPLAYCONFIG_PATH_INFO{})), uint32(len(paths)),
		uint32(unsafe.Sizeof(win32.DISPLAYCONFIG_MODE_INFO{})), uint32(len(modes)),
	})
	if len(paths) > 0 {
		buf.Write(unsafe.Slice((*byte)(unsafe.Pointer(&paths[0])), len(paths)*int(unsafe.Sizeof(paths[0]))))
	}
	if len(modes) > 0 {
		buf.Write(unsafe.Slice((*byte)(unsafe.Pointer(&modes[0])), len(modes)*int(unsafe.Sizeof(modes[0]))))
	}
	return buf.Bytes()
}

var errBadNative = errors.New("recovery data is corrupt or from an incompatible ScreenOps version")

func decodeConfig(b []byte) ([]win32.DISPLAYCONFIG_PATH_INFO, []win32.DISPLAYCONFIG_MODE_INFO, error) {
	if len(b) < 24 || !bytes.Equal(b[:8], nativeMagic[:]) {
		return nil, nil, errBadNative
	}
	le := binary.LittleEndian
	pSize, nPaths, mSize, nModes := le.Uint32(b[8:]), le.Uint32(b[12:]), le.Uint32(b[16:]), le.Uint32(b[20:])
	if pSize != uint32(unsafe.Sizeof(win32.DISPLAYCONFIG_PATH_INFO{})) || mSize != uint32(unsafe.Sizeof(win32.DISPLAYCONFIG_MODE_INFO{})) ||
		nPaths == 0 || nPaths > 64 || nModes > 256 {
		return nil, nil, errBadNative
	}
	body := b[24:]
	if uint64(len(body)) != uint64(pSize)*uint64(nPaths)+uint64(mSize)*uint64(nModes) {
		return nil, nil, errBadNative
	}
	paths := make([]win32.DISPLAYCONFIG_PATH_INFO, nPaths)
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&paths[0])), int(pSize*nPaths)), body)
	modes := make([]win32.DISPLAYCONFIG_MODE_INFO, nModes)
	if nModes > 0 {
		copy(unsafe.Slice((*byte)(unsafe.Pointer(&modes[0])), int(mSize*nModes)), body[pSize*nPaths:])
	}
	return paths, modes, nil
}
