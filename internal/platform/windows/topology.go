//go:build windows

package windows

import (
	"context"
	"fmt"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/platform/windows/win32"
)

// Topology implements display.Provider: a lossless diagnostic dump of the CCD arrays.
func (p *Provider) Topology(ctx context.Context, allPaths bool) (display.RawTopology, error) {
	if err := ctx.Err(); err != nil {
		return display.RawTopology{}, err
	}
	flags, flagName := win32.QDC_ONLY_ACTIVE_PATHS, "QDC_ONLY_ACTIVE_PATHS"
	if allPaths {
		flags, flagName = win32.QDC_ALL_PATHS, "QDC_ALL_PATHS"
	}
	paths, modes, err := queryConfig(flags)
	if err != nil {
		return display.RawTopology{}, fmt.Errorf("query display topology: %w", err)
	}
	t := display.RawTopology{QueryFlags: []string{flagName}}
	for i, pa := range paths {
		s, ti := pa.SourceInfo, pa.TargetInfo
		rot, _ := rotationDegrees(ti.Rotation)
		t.Paths = append(t.Paths, display.RawPath{
			Index:            i,
			Active:           pa.Flags&win32.DISPLAYCONFIG_PATH_ACTIVE != 0,
			Flags:            pa.Flags,
			SourceAdapter:    luidString(s.AdapterID),
			SourceID:         s.ID,
			SourceModeIndex:  modeIndex(s.ModeInfoIdx),
			SourceStatus:     s.StatusFlags,
			TargetAdapter:    luidString(ti.AdapterID),
			TargetID:         ti.ID,
			TargetModeIndex:  modeIndex(ti.ModeInfoIdx),
			OutputTechnology: outputTechnologyName(ti.OutputTechnology),
			Rotation:         rot,
			Scaling:          scalingName(ti.Scaling),
			RefreshRate:      display.Rational{Numerator: ti.RefreshRate.Numerator, Denominator: ti.RefreshRate.Denominator},
			ScanLineOrdering: ti.ScanLineOrdering,
			TargetAvailable:  ti.TargetAvailable != 0,
			TargetStatus:     ti.StatusFlags,
		})
	}
	for i := range modes {
		m := &modes[i]
		rm := display.RawMode{Index: i, Type: modeTypeName(m.InfoType), ID: m.ID, Adapter: luidString(m.AdapterID)}
		switch m.InfoType {
		case win32.DISPLAYCONFIG_MODE_INFO_TYPE_SOURCE:
			sm := m.SourceMode()
			rm.Source = &display.RawSourceMode{Width: sm.Width, Height: sm.Height, PixelFormat: sm.PixelFormat, X: sm.Position.X, Y: sm.Position.Y}
		case win32.DISPLAYCONFIG_MODE_INFO_TYPE_TARGET:
			v := m.TargetMode().TargetVideoSignalInfo
			rm.Target = &display.RawTargetMode{
				PixelRate:        v.PixelRate,
				HSyncFreq:        display.Rational{Numerator: v.HSyncFreq.Numerator, Denominator: v.HSyncFreq.Denominator},
				VSyncFreq:        display.Rational{Numerator: v.VSyncFreq.Numerator, Denominator: v.VSyncFreq.Denominator},
				ActiveWidth:      v.ActiveSize.Cx,
				ActiveHeight:     v.ActiveSize.Cy,
				TotalWidth:       v.TotalSize.Cx,
				TotalHeight:      v.TotalSize.Cy,
				VideoStandard:    v.VideoStandard,
				ScanLineOrdering: v.ScanLineOrdering,
			}
		case win32.DISPLAYCONFIG_MODE_INFO_TYPE_DESKTOP_IMAGE:
			d := m.DesktopImageInfo()
			rm.Desktop = &display.RawDesktopImage{
				PathSourceSize: display.Size{Width: int(d.PathSourceSize.X), Height: int(d.PathSourceSize.Y)},
				Region:         rectOf(d.DesktopImageRegion),
				Clip:           rectOf(d.DesktopImageClip),
			}
		}
		t.Modes = append(t.Modes, rm)
	}
	return t, nil
}

func modeIndex(idx uint32) int {
	if idx == win32.DISPLAYCONFIG_PATH_MODE_IDX_INVALID {
		return -1
	}
	return int(idx)
}

func rectOf(r win32.RECT) display.Rect {
	return display.Rect{X: int(r.Left), Y: int(r.Top), Width: int(r.Right - r.Left), Height: int(r.Bottom - r.Top)}
}
