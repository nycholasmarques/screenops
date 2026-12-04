package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/nycholasmarques/screenops/internal/ddc"
	"github.com/nycholasmarques/screenops/internal/display"
)

func TestDDCEntries(t *testing.T) {
	snap := display.Snapshot{Monitors: []display.Monitor{
		{ID: "ALP-1", Name: "ALPHA27Q", GDIDeviceName: `\\.\DISPLAY1`},
		{ID: "GMA-2", GDIDeviceName: `\\.\DISPLAY2`},
		{ID: "BTA-3", GDIDeviceName: `\\.\DISPLAY2`},
	}}
	in := uint32(0x0F)
	got := ddcEntries(snap, []ddc.Reading{
		{GDIDeviceName: `\\.\display1`, Capabilities: "(model(VG27A)vcp(60(0F 11)))", Input: &in},
		{GDIDeviceName: `\\.\DISPLAY2`, CapabilitiesErr: "GetCapabilitiesStringLength failed", InputErr: "x"},
		{GDIDeviceName: `\\.\DISPLAY9`, Capabilities: "broken"},
	})
	if got[0].MonitorID != "ALP-1" || got[0].Parsed == nil || len(got[0].Parsed.InputValues) != 2 {
		t.Fatalf("matched entry: %+v", got[0])
	}
	if got[1].MonitorID != "" || !strings.Contains(got[1].MatchWarning, "duplicated") || got[1].Parsed != nil {
		t.Fatalf("clone must not be matched: %+v", got[1])
	}
	if got[2].MatchWarning == "" || got[2].ParseError == "" {
		t.Fatalf("unknown device / bad caps: %+v", got[2])
	}
	var b bytes.Buffer
	printDDC(&b, got)
	for _, want := range []string{"0x0F [DisplayPort-1]", "0x11 [HDMI-1]", "failed after", "not understood"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, b.String())
		}
	}
}

func TestParseInputValue(t *testing.T) {
	for in, want := range map[string]uint8{"11": 0x11, "0x0F": 0x0F, "0X12": 0x12, "f": 0x0F} {
		if got, err := parseInputValue(in); err != nil || got != want {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
	for _, in := range []string{"", "HDMI-1", "100", "0", "0x"} {
		if _, err := parseInputValue(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}
