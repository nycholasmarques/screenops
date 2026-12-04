package services

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

type fakeAPIError struct{}

func (fakeAPIError) Error() string { return "SetDisplayConfig failed: ERROR_INVALID_PARAMETER (87)" }
func (fakeAPIError) APICall() (api, code string) {
	return "SetDisplayConfig", "ERROR_INVALID_PARAMETER (87)"
}

func TestDescribe(t *testing.T) {
	win := fmt.Errorf("windows rejected the configuration: %w", fakeAPIError{})
	d := Describe(win)
	if d.API != "SetDisplayConfig" || d.Code == "" || d.Action == "" || d.What == "" {
		t.Fatalf("win32 error: %+v", d)
	}
	d = Describe(fmt.Errorf("%w: gap", display.ErrInvalidChange))
	if d.API != "" || d.Action == "" {
		t.Fatalf("rule error: %+v", d)
	}
	if d := Describe(recovery.ErrBusy); d.Action == "" {
		t.Fatalf("busy: %+v", d)
	}
	if d := Describe(fmt.Errorf("plain")); d.Action != "" || d.What != "plain" {
		t.Fatalf("unknown: %+v", d)
	}
	var back ErrorInfo
	if err := json.Unmarshal(MarshalError(win), &back); err != nil || back.API != "SetDisplayConfig" {
		t.Fatalf("marshal: %+v %v", back, err)
	}
}
