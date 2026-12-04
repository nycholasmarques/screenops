package ddc

import (
	"errors"
	"slices"
	"testing"
)

func TestParseCapabilities(t *testing.T) {
	cases := []struct {
		name   string
		in     string
		model  string
		ver    string
		has    bool
		values []uint8
	}{
		{
			name:  "spaced",
			in:    "(prot(monitor)type(LCD)model(VG27A)cmds(01 02 03 07 0C E3 F3)vcp(02 04 05 08 10 12 14(05 08 0B) 16 60(11 12 0F) AC D6(01 04) DF)mswhql(1)mccs_ver(2.2))",
			model: "VG27A", ver: "2.2", has: true, values: []uint8{0x11, 0x12, 0x0F},
		},
		{
			name:  "unspaced",
			in:    "(prot(monitor)type(lcd)model(Gamma)vcp(02041060(0F11)D6(0104))mccs_ver(2.1))",
			model: "Gamma", ver: "2.1", has: true, values: []uint8{0x0F, 0x11},
		},
		{
			name: "no input source",
			in:   "(prot(monitor)vcp(02 10 12)mccs_ver(2.2))",
			ver:  "2.2",
		},
		{
			name: "input source without values",
			in:   "(vcp(10 60 D6(01 04)))",
			has:  true,
		},
		{
			name: "nested vendor list and trailing text",
			in:   "(vcp(60(0F 11 (AA BB) 12) E0(00 01)))garbage",
			has:  true, values: []uint8{0x0F, 0x11, 0x12},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := ParseCapabilities(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if c.Model != tc.model || c.MCCSVer != tc.ver || c.HasInputSource != tc.has || !slices.Equal(c.InputValues, tc.values) {
				t.Fatalf("got %+v", c)
			}
			if tc.has && tc.values == nil && c.InputValues != nil {
				t.Fatalf("values should be nil when none are listed: %v", c.InputValues)
			}
		})
	}
}

func TestParseCapabilitiesMalformed(t *testing.T) {
	for _, in := range []string{"", "prot(monitor)", "(vcp(60(0F 1", "(vcp(6G))", "(vcp((0F)))", "(model(x)"} {
		if _, err := ParseCapabilities(in); !errors.Is(err, ErrMalformed) {
			t.Errorf("%q: err = %v, want ErrMalformed", in, err)
		}
	}
}

func TestMCCSInputName(t *testing.T) {
	if MCCSInputName(0x0F) != "DisplayPort-1" || MCCSInputName(0x11) != "HDMI-1" || MCCSInputName(0x99) != "" {
		t.Fatal("unexpected names")
	}
}

func TestValidateInput(t *testing.T) {
	c := Capabilities{HasInputSource: true, InputValues: []uint8{0x0F, 0x11}}
	if err := ValidateInput(c, 0x11); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		c    Capabilities
		v    uint8
		want error
	}{
		{c, 0x12, ErrUndeclared},
		{Capabilities{}, 0x11, ErrNoInputSource},
		{Capabilities{HasInputSource: true}, 0x11, ErrNoInputValues},
	}
	for _, tc := range cases {
		if err := ValidateInput(tc.c, tc.v); !errors.Is(err, tc.want) {
			t.Errorf("%+v 0x%02X: %v, want %v", tc.c, tc.v, err, tc.want)
		}
	}
}

func TestCheckInput(t *testing.T) {
	c := Capabilities{HasInputSource: true, InputValues: []uint8{0x0F, 0x11}}
	if u, err := CheckInput(c, 0x90, false); u || !errors.Is(err, ErrUndeclared) {
		t.Fatalf("without the flag: %v %v", u, err)
	}
	if u, err := CheckInput(c, 0x90, true); !u || err != nil {
		t.Fatalf("with the flag: %v %v", u, err)
	}
	if u, err := CheckInput(c, 0x11, true); u || err != nil {
		t.Fatalf("declared value: %v %v", u, err)
	}
	if _, err := CheckInput(Capabilities{}, 0x90, true); !errors.Is(err, ErrNoInputSource) {
		t.Fatalf("no 0x60 must stay refused: %v", err)
	}
}
