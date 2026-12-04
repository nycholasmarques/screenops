package services

import (
	"errors"
	"testing"
)

func TestAutostartReadsBackTheRegistration(t *testing.T) {
	s, _, _ := newTestSettings(t)
	if _, err := s.SetAutostart(true); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("without hooks: %v", err)
	}
	registered := false
	ConnectAutostart(s, AutostartHooks{
		Enabled: func() (bool, error) { return registered, nil },
		Enable:  func() error { registered = true; return nil },
		Disable: func() error { registered = false; return nil },
	})
	if on, err := s.SetAutostart(true); err != nil || !on {
		t.Fatalf("enable: %v %v", on, err)
	}
	if on, err := s.SetAutostart(false); err != nil || on {
		t.Fatalf("disable: %v %v", on, err)
	}
	ConnectAutostart(s, AutostartHooks{
		Enabled: func() (bool, error) { return false, nil },
		Enable:  func() error { return errors.New("access denied") },
		Disable: func() error { return nil },
	})
	if _, err := s.SetAutostart(true); err == nil {
		t.Fatal("a registry failure must be reported")
	}
}
