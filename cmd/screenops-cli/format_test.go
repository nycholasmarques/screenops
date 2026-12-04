package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
)

func TestPrintListShowsUnknownForDisabled(t *testing.T) {
	ms := displaytest.ReferenceSetup()
	display.AssignIDs(ms)
	var buf bytes.Buffer
	printList(&buf, display.Snapshot{Monitors: ms})
	out := buf.String()
	for _, want := range []string{"ALPHA 27Q", "detected-disabled", "(weak)", "90° (portrait)", "-1440,-1165"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if !strings.Contains(lines[3], "unknown") {
		t.Errorf("disabled monitor should show unknown fields: %q", lines[3])
	}
}

func TestGroupModes(t *testing.T) {
	got := groupModes([]display.Mode{
		{Width: 2560, Height: 1440, RefreshHz: 240}, {Width: 2560, Height: 1440, RefreshHz: 144},
		{Width: 1920, Height: 1080, RefreshHz: 60},
	})
	want := []string{"2560x1440: 240, 144", "1920x1080: 60"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %v", got)
	}
}
