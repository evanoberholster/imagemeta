package imagemeta

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
	"time"
)

// jpegWithIFD0Last builds a JPEG whose APP1 payload stores the ExifIFD
// and its values first and IFD0 last, as Sony cameras write it. IFD0's
// next-IFD offset is nextIFD.
func jpegWithIFD0Last(nextIFD uint32) []byte {
	le := binary.LittleEndian
	const (
		exifIFD = 8
		value   = exifIFD + 18
		ifd0    = value + 20
	)
	tiff := make([]byte, ifd0+18)
	copy(tiff, "II*\x00")
	le.PutUint32(tiff[4:], ifd0)

	le.PutUint16(tiff[exifIFD:], 1)
	le.PutUint16(tiff[exifIFD+2:], 0x9003) // DateTimeOriginal
	le.PutUint16(tiff[exifIFD+4:], 2)      // ASCII
	le.PutUint32(tiff[exifIFD+6:], 20)
	le.PutUint32(tiff[exifIFD+10:], value)
	copy(tiff[value:], "2026:12:20 16:27:14\x00")

	le.PutUint16(tiff[ifd0:], 1)
	le.PutUint16(tiff[ifd0+2:], 0x8769) // ExifIFD pointer
	le.PutUint16(tiff[ifd0+4:], 4)      // LONG
	le.PutUint32(tiff[ifd0+6:], 1)
	le.PutUint32(tiff[ifd0+10:], exifIFD)
	le.PutUint32(tiff[ifd0+14:], nextIFD)

	var b bytes.Buffer
	app1 := []byte{0xFF, 0xD8, 0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(app1[4:], uint16(2+6+len(tiff)))
	b.Write(app1)
	b.WriteString("Exif\x00\x00")
	b.Write(tiff)
	b.Write([]byte{0xFF, 0xD9})
	return b.Bytes()
}

func TestDecodeJPEGWithIFD0AfterExifIFD(t *testing.T) {
	t.Parallel()
	for name, next := range map[string]uint32{
		"no next ifd":               0,
		"next ifd points at itself": 8 + 18 + 20,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e, err := Decode(bytes.NewReader(jpegWithIFD0Last(next)))
			if err != nil {
				t.Fatalf("Decode() error = %v", err)
			}
			want := time.Date(2026, 12, 20, 16, 27, 14, 0, time.UTC)
			if got := e.OriginalDate(); !got.Equal(want) {
				t.Fatalf("OriginalDate() = %v, want %v", got, want)
			}
		})
	}
}

func TestDecodeJPEGSampleReadsIFD0(t *testing.T) {
	t.Parallel()
	f, err := os.Open("testImages/JPEG.jpg")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	e, err := Decode(f)
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if e.IFD0.Make != "GoPro" || e.IFD0.Model != "HERO4 Silver" {
		t.Fatalf("Make, Model = %q, %q; want GoPro, HERO4 Silver", e.IFD0.Make, e.IFD0.Model)
	}
	want := time.Date(2016, 10, 11, 16, 59, 50, 0, time.UTC)
	if got := e.OriginalDate(); !got.Equal(want) {
		t.Fatalf("OriginalDate() = %v, want %v", got, want)
	}
}
