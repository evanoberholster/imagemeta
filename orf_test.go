package imagemeta

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/evanoberholster/imagemeta/imagetype"
	"github.com/evanoberholster/imagemeta/meta/exif"
)

// orfEntry is one IFD entry of a synthetic ORF; data holds the value bytes,
// stored inline when they fit in four bytes, else after the IFDs.
type orfEntry struct {
	tag, typ uint16
	count    uint32
	data     []byte
}

// buildORF assembles a minimal Olympus ORF: a TIFF with the ORF magic
// ("IIRO" or "MMOR") holding Make and Model in IFD0, DateTimeOriginal in the
// Exif IFD and a position in the GPS IFD. Synthetic: no real camera data.
func buildORF(end binary.AppendByteOrder, magic string, lat, lon float64) []byte {
	const (
		tagMake        = 0x010F
		tagModel       = 0x0110
		tagExifIFD     = 0x8769
		tagGPSIFD      = 0x8825
		tagDateTimeOrg = 0x9003
		tagGPSLatRef   = 0x0001
		tagGPSLat      = 0x0002
		tagGPSLonRef   = 0x0003
		tagGPSLon      = 0x0004
		typeASCII      = 2
		typeLong       = 4
		typeRational   = 5
	)
	ascii := func(s string) []byte { return append([]byte(s), 0) }
	long := func(v uint32) []byte { return end.AppendUint32(nil, v) }
	dms := func(deg float64) []byte {
		deg = math.Abs(deg)
		d := math.Floor(deg)
		m := math.Floor((deg - d) * 60)
		s := ((deg-d)*60 - m) * 60 * 1000
		b := end.AppendUint32(nil, uint32(d))
		b = end.AppendUint32(b, 1)
		b = end.AppendUint32(b, uint32(m))
		b = end.AppendUint32(b, 1)
		b = end.AppendUint32(b, uint32(math.Round(s)))
		return end.AppendUint32(b, 1000)
	}
	ref := func(v float64, pos, neg string) []byte {
		if v < 0 {
			return ascii(neg)
		}
		return ascii(pos)
	}

	ifdSize := func(n int) uint32 { return uint32(2 + n*12 + 4) }
	const (
		ifd0Entries = 4
		exifEntries = 1
		gpsEntries  = 4
	)
	ifd0Off := uint32(8)
	exifOff := ifd0Off + ifdSize(ifd0Entries)
	gpsOff := exifOff + ifdSize(exifEntries)
	dataOff := gpsOff + ifdSize(gpsEntries)

	var data []byte
	writeIFD := func(entries []orfEntry) []byte {
		b := end.AppendUint16(nil, uint16(len(entries)))
		for _, e := range entries {
			b = end.AppendUint16(b, e.tag)
			b = end.AppendUint16(b, e.typ)
			b = end.AppendUint32(b, e.count)
			if len(e.data) <= 4 {
				slot := make([]byte, 4)
				copy(slot, e.data)
				b = append(b, slot...)
				continue
			}
			b = end.AppendUint32(b, dataOff+uint32(len(data)))
			data = append(data, e.data...)
			if len(data)%2 == 1 {
				data = append(data, 0) // word alignment
			}
		}
		return end.AppendUint32(b, 0) // no next IFD
	}

	makeStr, model, when := "OLYMPUS IMAGING CORP.", "E-M10", "2021:06:05 14:30:15"
	ifd0 := writeIFD([]orfEntry{
		{tagMake, typeASCII, uint32(len(makeStr) + 1), ascii(makeStr)},
		{tagModel, typeASCII, uint32(len(model) + 1), ascii(model)},
		{tagExifIFD, typeLong, 1, long(exifOff)},
		{tagGPSIFD, typeLong, 1, long(gpsOff)},
	})
	exifIFD := writeIFD([]orfEntry{
		{tagDateTimeOrg, typeASCII, uint32(len(when) + 1), ascii(when)},
	})
	gpsIFD := writeIFD([]orfEntry{
		{tagGPSLatRef, typeASCII, 2, ref(lat, "N", "S")},
		{tagGPSLat, typeRational, 3, dms(lat)},
		{tagGPSLonRef, typeASCII, 2, ref(lon, "E", "W")},
		{tagGPSLon, typeRational, 3, dms(lon)},
	})

	buf := append([]byte(magic), end.AppendUint32(nil, ifd0Off)...)
	buf = append(buf, ifd0...)
	buf = append(buf, exifIFD...)
	buf = append(buf, gpsIFD...)
	return append(buf, data...)
}

func TestDecodeORF(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		end      binary.AppendByteOrder
		magic    string
		lat, lon float64
	}{
		{name: "IIRO", end: binary.LittleEndian, magic: "IIRO", lat: 12.5, lon: -45.25},
		{name: "IIRS", end: binary.LittleEndian, magic: "IIRS", lat: -33.75, lon: 151.125},
		{name: "MMOR", end: binary.BigEndian, magic: "MMOR", lat: 1.5, lon: 2.75},
	}
	decoders := []struct {
		name   string
		decode func([]byte) (exif.Exif, error)
	}{
		{"Decode", func(b []byte) (exif.Exif, error) { return Decode(bytes.NewReader(b)) }},
		{"DecodeTiff", func(b []byte) (exif.Exif, error) { return DecodeTiff(bytes.NewReader(b)) }},
		{"exif.Parse", func(b []byte) (exif.Exif, error) { return exif.Parse(bytes.NewReader(b)) }},
	}

	for _, tt := range tests {
		data := buildORF(tt.end, tt.magic, tt.lat, tt.lon)
		for _, d := range decoders {
			t.Run(tt.name+"/"+d.name, func(t *testing.T) {
				t.Parallel()
				ex, err := d.decode(data)
				if err != nil {
					t.Fatalf("%s: %v", d.name, err)
				}
				if d.name != "exif.Parse" && ex.ImageType != imagetype.ImageORF {
					t.Fatalf("ImageType = %s, want %s", ex.ImageType, imagetype.ImageORF)
				}
				if !strings.Contains(strings.ToLower(ex.IFD0.Make), "olympus") {
					t.Fatalf("Make = %q, want Olympus", ex.IFD0.Make)
				}
				if ex.IFD0.Model != "E-M10" {
					t.Fatalf("Model = %q, want E-M10", ex.IFD0.Model)
				}
				want := time.Date(2021, 6, 5, 14, 30, 15, 0, time.UTC)
				if got := ex.OriginalDate(); !got.Equal(want) && got.Format(time.DateTime) != want.Format(time.DateTime) {
					t.Fatalf("OriginalDate = %v, want %v", got, want)
				}
				if math.Abs(ex.GPS.Latitude()-tt.lat) > 1e-6 || math.Abs(ex.GPS.Longitude()-tt.lon) > 1e-6 {
					t.Fatalf("GPS = %v, %v, want %v, %v", ex.GPS.Latitude(), ex.GPS.Longitude(), tt.lat, tt.lon)
				}
			})
		}
	}
}
