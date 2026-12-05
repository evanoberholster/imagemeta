package imagemeta

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
	"time"
)

// appleEntry is one IFD entry of a synthetic Apple JPEG; data holds the
// value bytes, stored inline when they fit in four bytes.
type appleEntry struct {
	tag, typ uint16
	count    uint32
	data     []byte
}

// buildAppleJPEG assembles a minimal JPEG as iOS writes it, all synthetic:
// IFD0 (Make, Model), the Exif IFD (DateTimeOriginal, MakerNote) and IFD1
// (thumbnail) directly after the maker note. The maker note is
//
//	"Apple iOS\0" 00 01 "MM" | IFD | values
//
// i.e. a 14-byte header, with value offsets relative to the start of the
// maker note (as ExifTool reads them). The last value ends exactly where
// the maker note ends, as in iOS files.
func buildAppleJPEG() []byte {
	be := binary.BigEndian
	const (
		typeASCII     = 2
		typeShort     = 3
		typeLong      = 4
		typeUndefined = 7
		typeSLong     = 9
		typeSRational = 10
	)
	ascii := func(s string) []byte { return append([]byte(s), 0) }
	u32 := func(v uint32) []byte { return be.AppendUint32(nil, v) }
	srat := func(vals ...int32) []byte {
		var b []byte
		for i := 0; i < len(vals); i += 2 {
			b = be.AppendUint32(b, uint32(vals[i]))
			b = be.AppendUint32(b, uint32(vals[i+1]))
		}
		return b
	}

	// ifd writes an IFD whose values that do not fit go to dataOff (an
	// offset as the reader sees it). It returns the IFD and those values.
	ifd := func(entries []appleEntry, dataOff, next uint32) (dir, data []byte) {
		dir = be.AppendUint16(nil, uint16(len(entries)))
		for _, e := range entries {
			dir = be.AppendUint16(dir, e.tag)
			dir = be.AppendUint16(dir, e.typ)
			dir = be.AppendUint32(dir, e.count)
			if len(e.data) <= 4 {
				slot := make([]byte, 4)
				copy(slot, e.data)
				dir = append(dir, slot...)
				continue
			}
			dir = be.AppendUint32(dir, dataOff+uint32(len(data)))
			data = append(data, e.data...)
		}
		return be.AppendUint32(dir, next), data
	}
	size := func(n int) uint32 { return uint32(2 + 12*n + 4) }

	// Maker note, laid out on its own first (offsets relative to its start).
	// The tags of iOS 11/12 maker notes, with made-up values.
	mkEntries := []appleEntry{
		{0x0001, typeSLong, 1, u32(9)},                       // MakerNoteVersion
		{0x0002, typeUndefined, 558, make([]byte, 558)},      // binary blob
		{0x0003, typeUndefined, 104, make([]byte, 104)},      // RunTime (plist)
		{0x0004, typeSLong, 1, u32(1)},                       // AEStable
		{0x0005, typeSLong, 1, u32(201)},                     // AETarget
		{0x0006, typeSLong, 1, u32(187)},                     // AEAverage
		{0x0007, typeSLong, 1, u32(1)},                       // AFStable
		{0x0008, typeSRational, 3, srat(-1, 4, 3, 4, -5, 8)}, // AccelerationVector
		{0x000c, typeSRational, 2, srat(3, 2, 7, 4)},         // FocusDistanceRange
		{0x000d, typeSLong, 1, u32(12)},
		{0x000e, typeSLong, 1, u32(0)},
		{0x0010, typeSLong, 1, u32(1)},
		{0x0014, typeSLong, 1, u32(1)},
		{0x0017, typeSLong, 1, u32(0)},
		{0x0019, typeSLong, 1, u32(0)},
		{0x001f, typeSLong, 1, u32(0)},
	}
	const mkHeaderLen = 14
	mkDir, mkData := ifd(mkEntries, mkHeaderLen+size(len(mkEntries)), 0)
	makerNote := append([]byte("Apple iOS\x00\x00\x01MM"), mkDir...)
	makerNote = append(makerNote, mkData...)

	when := "2019:03:04 05:06:07"
	ifd0Off := uint32(8)
	ifd0N, exifN, ifd1N := 3, 2, 6
	exifOff := ifd0Off + size(ifd0N) + 32 // room for Make and Model
	mkOff := exifOff + size(exifN) + 20   // room for DateTimeOriginal
	ifd1Off := mkOff + uint32(len(makerNote))
	thumbOff := ifd1Off + size(ifd1N) + 16 // after the two resolutions
	thumb := []byte{0xFF, 0xD8, 0xFF, 0xD9}

	ifd0, ifd0Data := ifd([]appleEntry{
		{0x010F, typeASCII, 6, ascii("Apple")},
		{0x0110, typeASCII, 9, ascii("iPhone 8")},
		{0x8769, typeLong, 1, u32(exifOff)},
	}, ifd0Off+size(ifd0N), ifd1Off)
	exif, exifData := ifd([]appleEntry{
		{0x9003, typeASCII, uint32(len(when) + 1), ascii(when)},
		{0x927C, typeUndefined, uint32(len(makerNote)), makerNote},
	}, exifOff+size(exifN), 0)
	// exifData holds DateTimeOriginal (20 bytes) and then the maker note.
	// IFD1 as iOS writes it; its resolutions follow it, then the thumbnail.
	ifd1, ifd1Data := ifd([]appleEntry{
		{0x0103, typeShort, 1, []byte{0, 6}},
		{0x011A, 5, 1, srat(72, 1)},
		{0x011B, 5, 1, srat(72, 1)},
		{0x0128, typeShort, 1, []byte{0, 2}},
		{0x0201, typeLong, 1, u32(thumbOff)},
		{0x0202, typeLong, 1, u32(uint32(len(thumb)))},
	}, ifd1Off+size(ifd1N), 0)

	tiff := append([]byte("MM\x00*"), u32(ifd0Off)...)
	tiff = append(tiff, ifd0...)
	tiff = append(tiff, ifd0Data...)
	tiff = append(tiff, make([]byte, int(exifOff)-len(tiff))...)
	tiff = append(tiff, exif...)
	tiff = append(tiff, exifData...)
	if len(tiff) != int(ifd1Off) {
		panic("synthetic Apple JPEG: layout")
	}
	tiff = append(tiff, ifd1...)
	tiff = append(tiff, ifd1Data...)
	tiff = append(tiff, thumb...)

	app1 := append([]byte("Exif\x00\x00"), tiff...)
	b := []byte{0xFF, 0xD8, 0xFF, 0xE1}
	b = be.AppendUint16(b, uint16(len(app1)+2))
	b = append(b, app1...)
	b = append(b, 0xFF, 0xC0, 0x00, 0x0B, 0x08, 0x00, 0x01, 0x00, 0x01, 0x01, 0x01, 0x11, 0x00)
	return append(b, 0xFF, 0xD9)
}

// TestDecodeAppleMakerNote: the Apple maker note has a 14-byte header and
// offsets relative to its start. Read with a 26-byte header and offsets
// from its end, the last value runs past the maker note into IFD1, which
// is then read from the wrong place, and Decode fails with "the data is
// not long enough" (seen with JPEGs from iOS 11 and 12).
func TestDecodeAppleMakerNote(t *testing.T) {
	t.Parallel()

	ex, err := Decode(bytes.NewReader(buildAppleJPEG()))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if got, want := ex.ExifIFD.DateTimeOriginal, time.Date(2019, 3, 4, 5, 6, 7, 0, time.UTC); !got.Equal(want) {
		t.Errorf("DateTimeOriginal = %v, want %v", got, want)
	}
	if ex.IFD0.Model != "iPhone 8" {
		t.Errorf("Model = %q", ex.IFD0.Model)
	}
	a := ex.MakerNote.Apple
	if a == nil {
		t.Fatal("Apple maker note not parsed")
	}
	if a.MakerNoteVersion != 9 || a.AETarget != 201 || a.AEAverage != 187 || !a.AEStable || !a.AFStable {
		t.Errorf("Apple maker note = version %d, AETarget %d, AEAverage %d, AEStable %v, AFStable %v; want 9, 201, 187, true, true",
			a.MakerNoteVersion, a.AETarget, a.AEAverage, a.AEStable, a.AFStable)
	}
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-9 }
	if v := a.AccelerationVector; !near(v[0], -0.25) || !near(v[1], 0.75) || !near(v[2], -0.625) {
		t.Errorf("AccelerationVector = %v, want [-0.25 0.75 -0.625]", v)
	}
	if v := a.FocusDistanceRange; !near(v[0], 1.5) || !near(v[1], 1.75) {
		t.Errorf("FocusDistanceRange = %v, want [1.5 1.75]", v)
	}
}
