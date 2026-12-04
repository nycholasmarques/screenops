// Package edid parses the 128-byte EDID base block (VESA E-EDID 1.3/1.4).
// Only the fields ScreenOps needs for identification are decoded.
package edid

import (
	"errors"
	"fmt"
	"strings"
)

// Info is the decoded subset of an EDID base block.
type Info struct {
	ManufacturerID  string // 3-letter PNP ID, e.g. "AUS"
	ProductCode     uint16
	SerialNumber    uint32 // numeric serial from bytes 12-15 (0 if unused)
	SerialString    string // Display Product Serial Number descriptor (0xFF), if present
	Name            string // Display Product Name descriptor (0xFC), if present
	Week            int
	Year            int
	Version         string // e.g. "1.4"
	WidthCM         int    // physical width, 0 if undefined
	HeightCM        int
	PreferredWidth  int // from the first detailed timing descriptor
	PreferredHeight int
	ChecksumValid   bool
}

var header = [8]byte{0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00}

// ErrInvalid is returned for data that is not an EDID base block.
var ErrInvalid = errors.New("edid: invalid base block")

// Parse decodes the first 128 bytes of raw EDID data. Extension blocks are ignored.
func Parse(raw []byte) (Info, error) {
	var info Info
	if len(raw) < 128 {
		return info, fmt.Errorf("%w: %d bytes", ErrInvalid, len(raw))
	}
	b := raw[:128]
	for i := range header {
		if b[i] != header[i] {
			return info, fmt.Errorf("%w: bad header", ErrInvalid)
		}
	}
	var sum byte
	for _, v := range b {
		sum += v
	}
	info.ChecksumValid = sum == 0

	info.ManufacturerID = DecodePNPID(uint16(b[8])<<8 | uint16(b[9]))
	info.ProductCode = uint16(b[10]) | uint16(b[11])<<8
	info.SerialNumber = uint32(b[12]) | uint32(b[13])<<8 | uint32(b[14])<<16 | uint32(b[15])<<24
	info.Week = int(b[16])
	info.Year = int(b[17]) + 1990
	info.Version = fmt.Sprintf("%d.%d", b[18], b[19])
	info.WidthCM = int(b[21])
	info.HeightCM = int(b[22])

	for i := 0; i < 4; i++ {
		d := b[54+18*i : 54+18*(i+1)]
		if d[0] != 0 || d[1] != 0 {
			// Detailed timing descriptor; the first one is the preferred mode.
			if i == 0 {
				info.PreferredWidth = int(d[2]) | int(d[4]&0xF0)<<4
				info.PreferredHeight = int(d[5]) | int(d[7]&0xF0)<<4
			}
			continue
		}
		switch d[3] {
		case 0xFF:
			info.SerialString = descriptorText(d[5:18])
		case 0xFC:
			info.Name = descriptorText(d[5:18])
		}
	}
	return info, nil
}

// DecodePNPID decodes the big-endian packed manufacturer ID (EDID bytes 8-9):
// bit 15 reserved, then three 5-bit letters where 1 = 'A'.
func DecodePNPID(v uint16) string {
	c := func(x uint16) byte {
		x &= 0x1F
		if x < 1 || x > 26 {
			return '?'
		}
		return byte('A' + x - 1)
	}
	return string([]byte{c(v >> 10), c(v >> 5), c(v)})
}

func descriptorText(b []byte) string {
	s := string(b)
	if i := strings.IndexByte(s, 0x0A); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7E {
			return -1
		}
		return r
	}, s))
}

// PlausibleSerial reports whether the numeric serial looks like a real
// per-unit value rather than a placeholder many monitors ship with.
func PlausibleSerial(n uint32) bool {
	switch n {
	case 0, 0x01010101, 0xFFFFFFFF, 1:
		return false
	}
	return true
}
