package edid

import (
	"errors"
	"testing"
)

// buildEDID creates a synthetic, checksum-valid base block.
func buildEDID(t *testing.T) []byte {
	t.Helper()
	b := make([]byte, 128)
	copy(b, header[:])
	// "ALP": A=1, L=12, P=16 -> 0b0_00001_01100_10000 = 0x0590
	b[8], b[9] = 0x05, 0x90
	b[10], b[11] = 0x27, 0x1A // product 0x1A27
	b[12], b[13], b[14], b[15] = 0x78, 0x56, 0x34, 0x12
	b[16], b[17] = 10, 33 // week 10, 2023
	b[18], b[19] = 1, 4
	b[21], b[22] = 60, 34
	// DTD #1: pixel clock non-zero, 2560x1440
	d := b[54:72]
	d[0], d[1] = 0x01, 0x02
	d[2] = 0x00      // 2560 = 0xA00 -> low 0x00
	d[4] = 0xA0      // high nibble 0xA
	d[5] = 0xA0      // 1440 = 0x5A0 -> low 0xA0
	d[7] = 0x50      // high nibble 0x5
	name := b[72:90] // name descriptor
	name[3] = 0xFC
	copy(name[5:], "ALPHA 27Q\n   ")
	serial := b[90:108]
	serial[3] = 0xFF
	copy(serial[5:], "R9LMQS012345\n")
	var sum byte
	for _, v := range b[:127] {
		sum += v
	}
	b[127] = byte(0x100 - int(sum))
	return b
}

func TestParse(t *testing.T) {
	info, err := Parse(buildEDID(t))
	if err != nil {
		t.Fatal(err)
	}
	if !info.ChecksumValid {
		t.Error("checksum should be valid")
	}
	if info.ManufacturerID != "ALP" {
		t.Errorf("manufacturer = %q", info.ManufacturerID)
	}
	if info.ProductCode != 0x1A27 {
		t.Errorf("product = %#x", info.ProductCode)
	}
	if info.SerialNumber != 0x12345678 {
		t.Errorf("serial = %#x", info.SerialNumber)
	}
	if info.Name != "ALPHA 27Q" {
		t.Errorf("name = %q", info.Name)
	}
	if info.SerialString != "R9LMQS012345" {
		t.Errorf("serial string = %q", info.SerialString)
	}
	if info.Year != 2023 || info.Week != 10 || info.Version != "1.4" {
		t.Errorf("date/version = %d/%d %s", info.Week, info.Year, info.Version)
	}
	if info.PreferredWidth != 2560 || info.PreferredHeight != 1440 {
		t.Errorf("preferred = %dx%d", info.PreferredWidth, info.PreferredHeight)
	}
	if info.WidthCM != 60 || info.HeightCM != 34 {
		t.Errorf("size = %dx%d cm", info.WidthCM, info.HeightCM)
	}
}

func TestParseInvalid(t *testing.T) {
	if _, err := Parse(make([]byte, 10)); !errors.Is(err, ErrInvalid) {
		t.Errorf("short input: err = %v", err)
	}
	if _, err := Parse(make([]byte, 128)); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad header: err = %v", err)
	}
	b := buildEDID(t)
	b[127]++
	info, err := Parse(b)
	if err != nil || info.ChecksumValid {
		t.Errorf("bad checksum should parse with ChecksumValid=false, got %v %v", info.ChecksumValid, err)
	}
}

func TestDecodePNPID(t *testing.T) {
	if got := DecodePNPID(0x0590); got != "ALP" {
		t.Errorf("got %q", got)
	}
	// "GMA": G=7 M=13 A=1 -> 00111 01101 00001 = 0x1DA1
	if got := DecodePNPID(0x1DA1); got != "GMA" {
		t.Errorf("got %q", got)
	}
}

func TestPlausibleSerial(t *testing.T) {
	for _, n := range []uint32{0, 1, 0x01010101, 0xFFFFFFFF} {
		if PlausibleSerial(n) {
			t.Errorf("%#x should not be plausible", n)
		}
	}
	if !PlausibleSerial(0x12345678) {
		t.Error("0x12345678 should be plausible")
	}
}
