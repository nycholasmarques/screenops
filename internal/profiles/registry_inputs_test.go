package profiles

import (
	"errors"
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
)

func TestRegistryInputNames(t *testing.T) {
	r := Registry{Monitors: []KnownMonitor{{Ref: MonitorRef{ID: "ALP-1"}}}}
	if err := r.SetInputName("ALP-1", 0x11, "  Game "); err != nil {
		t.Fatal(err)
	}
	if err := r.SetInputName("ALP-1", 0x0F, "PC"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetInputName("ALP-1", 0x12, "game"); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("duplicate name: %v", err)
	}
	k, _ := r.Known("ALP-1")
	if len(k.Inputs) != 2 || k.Inputs[0] != (InputName{0x0F, "PC"}) || k.Inputs[1] != (InputName{0x11, "Game"}) {
		t.Fatalf("inputs: %+v", k.Inputs)
	}
	// Renaming an input to its own name, and clearing it.
	if err := r.SetInputName("ALP-1", 0x11, "Game"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetInputName("ALP-1", 0x11, ""); err != nil {
		t.Fatal(err)
	}
	if k, _ := r.Known("ALP-1"); len(k.Inputs) != 1 {
		t.Fatalf("after clear: %+v", k.Inputs)
	}
	if err := r.SetInputName("nope", 0x11, "x"); !errors.Is(err, display.ErrNotFound) {
		t.Fatalf("unknown monitor: %v", err)
	}
	if err := r.SetInputsUnsupported("ALP-1", true); err != nil {
		t.Fatal(err)
	}
	if k, _ := r.Known("ALP-1"); !k.InputsUnsupported {
		t.Fatal("not marked")
	}
}
