package main

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/nycholasmarques/screenops/internal/display"
)

const unknown = "unknown"

func printList(w io.Writer, s display.Snapshot) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tSTATE\tPRIMARY\tRESOLUTION\tREFRESH\tORIENT.\tPOSITION\tCONNECTION")
	for _, m := range s.Monitors {
		id := m.ID
		if m.Strength == display.IdentityWeak {
			id += " (weak)"
		}
		if m.Ambiguous {
			id += " (AMBIGUOUS)"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			id, orDash(m.Name), m.State, yesNo(m.Primary), resolution(m), refresh(m), orientation(m), position(m), orDash(m.Connection))
	}
	tw.Flush()
	if len(s.Monitors) == 0 {
		fmt.Fprintln(w, "\nNo monitors reported by Windows.")
	}
	for _, warn := range s.Warnings {
		fmt.Fprintln(w, "warning:", warn)
	}
}

func printInspect(w io.Writer, m display.Monitor) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	row := func(k, v string) { fmt.Fprintf(tw, "%s\t%s\n", k, v) }
	row("ID", m.ID)
	row("Identity strength", string(m.Strength))
	row("Ambiguous", yesNo(m.Ambiguous))
	row("Name", orDash(m.Name))
	row("State", string(m.State))
	row("Primary", yesNo(m.Primary))
	row("Connection", orDash(m.Connection))
	row("Resolution", resolution(m))
	row("Refresh rate", refresh(m))
	if m.Refresh != nil {
		row("Refresh (exact)", fmt.Sprintf("%d/%d", m.Refresh.Numerator, m.Refresh.Denominator))
	}
	row("Orientation", orientation(m))
	row("Desktop bounds", rect(m.Bounds))
	row("Work area", rect(m.WorkArea))
	if m.NativeResolution != nil {
		row("Native resolution", fmt.Sprintf("%dx%d", m.NativeResolution.Width, m.NativeResolution.Height))
	} else {
		row("Native resolution", unknown)
	}
	if m.DiagonalInches > 0 {
		row("Diagonal (EDID)", fmt.Sprintf("%.1f\"", m.DiagonalInches))
	}
	row("GDI device (volatile)", orDash(m.GDIDeviceName))
	id := m.Identity
	row("Manufacturer / product", fmt.Sprintf("%s / %s", orDash(id.ManufacturerID), orDash(id.ProductCode)))
	serial := id.SerialString
	if serial == "" && id.SerialNumber != 0 {
		serial = fmt.Sprintf("%d (numeric)", id.SerialNumber)
	}
	row("Serial", orDash(serial))
	row("EDID name", orDash(id.EDIDName))
	if id.ManufactureYear > 0 {
		row("Manufactured", fmt.Sprint(id.ManufactureYear))
	}
	row("Device path", orDash(id.DevicePath))
	row("Device instance", orDash(id.DeviceInstance))
	row("Connector instance", fmt.Sprint(id.ConnectorInstance))
	row("Adapter", orDash(id.AdapterDevicePath))
	row("Volatile ids", fmt.Sprintf("LUID %s, source %d, target %d", m.Volatile.AdapterLUID, m.Volatile.SourceID, m.Volatile.TargetID))
	row("Available modes", fmt.Sprint(len(m.AvailableModes)))
	tw.Flush()

	if len(m.AvailableModes) > 0 {
		fmt.Fprintln(w, "\nModes (resolution: refresh rates):")
		for _, line := range groupModes(m.AvailableModes) {
			fmt.Fprintln(w, "  "+line)
		}
	}
	if len(m.Unavailable) > 0 {
		fmt.Fprintln(w, "\nUnavailable fields:")
		for _, u := range m.Unavailable {
			fmt.Fprintf(w, "  %s: %s\n", u.Field, u.Reason)
		}
	}
}

func groupModes(modes []display.Mode) []string {
	var out []string
	var curKey string
	var rates []string
	flush := func() {
		if curKey != "" {
			out = append(out, curKey+": "+strings.Join(rates, ", "))
		}
	}
	for _, md := range modes {
		k := fmt.Sprintf("%dx%d", md.Width, md.Height)
		if k != curKey {
			flush()
			curKey, rates = k, nil
		}
		rates = append(rates, fmt.Sprintf("%d", md.RefreshHz))
	}
	flush()
	return out
}

func printTopology(w io.Writer, t display.RawTopology) {
	fmt.Fprintf(w, "Query: %s — %d paths, %d modes\n\n", strings.Join(t.QueryFlags, "|"), len(t.Paths), len(t.Modes))
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "PATH\tACTIVE\tSOURCE (LUID/id/mode)\tTARGET (LUID/id/mode)\tAVAIL\tOUTPUT\tROT\tREFRESH")
	for _, p := range t.Paths {
		fmt.Fprintf(tw, "%d\t%s\t%s/%d/%d\t%s/%d/%d\t%s\t%s\t%d\t%s\n",
			p.Index, yesNo(p.Active), p.SourceAdapter, p.SourceID, p.SourceModeIndex,
			p.TargetAdapter, p.TargetID, p.TargetModeIndex, yesNo(p.TargetAvailable), p.OutputTechnology, p.Rotation, p.RefreshRate.String())
	}
	tw.Flush()
	fmt.Fprintln(w)
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "MODE\tTYPE\tID\tDETAILS")
	for _, m := range t.Modes {
		var d string
		switch {
		case m.Source != nil:
			d = fmt.Sprintf("%dx%d at (%d,%d) format %d", m.Source.Width, m.Source.Height, m.Source.X, m.Source.Y, m.Source.PixelFormat)
		case m.Target != nil:
			d = fmt.Sprintf("active %dx%d total %dx%d vsync %s pixel rate %d", m.Target.ActiveWidth, m.Target.ActiveHeight, m.Target.TotalWidth, m.Target.TotalHeight, m.Target.VSyncFreq.String(), m.Target.PixelRate)
		case m.Desktop != nil:
			d = fmt.Sprintf("source %dx%d region %s", m.Desktop.PathSourceSize.Width, m.Desktop.PathSourceSize.Height, rect(&m.Desktop.Region))
		}
		fmt.Fprintf(tw, "%d\t%s\t%d\t%s\n", m.Index, m.Type, m.ID, d)
	}
	tw.Flush()
}

func resolution(m display.Monitor) string {
	if m.Resolution == nil {
		return unknown
	}
	return fmt.Sprintf("%dx%d", m.Resolution.Width, m.Resolution.Height)
}

func refresh(m display.Monitor) string {
	if m.Refresh == nil {
		return unknown
	}
	return fmt.Sprintf("%.2f Hz", m.RefreshHz)
}

func orientation(m display.Monitor) string {
	if m.Orientation == nil {
		return unknown
	}
	o := int(*m.Orientation)
	if m.Orientation.Portrait() {
		return fmt.Sprintf("%d° (portrait)", o)
	}
	return fmt.Sprintf("%d°", o)
}

func position(m display.Monitor) string {
	if m.Bounds == nil {
		return unknown
	}
	return fmt.Sprintf("%d,%d", m.Bounds.X, m.Bounds.Y)
}

func rect(r *display.Rect) string {
	if r == nil {
		return unknown
	}
	return fmt.Sprintf("%dx%d at (%d,%d)", r.Width, r.Height, r.X, r.Y)
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}
