package imagetype

import (
	"bytes"
	"testing"
)

func TestScanORF(t *testing.T) {
	t.Parallel()

	header := func(magic string) []byte {
		buf := make([]byte, scanHeaderLength)
		copy(buf, magic)
		buf[4] = 8 // first IFD at offset 8
		return buf
	}

	tests := []struct {
		name string
		buf  []byte
		want ImageType
	}{
		{name: "IIRO", buf: header("IIRO"), want: ImageORF},
		{name: "IIRS", buf: header("IIRS"), want: ImageORF},
		{name: "MMOR", buf: header("MMOR"), want: ImageORF},
		{name: "classic TIFF stays TIFF", buf: header("II*\x00"), want: ImageTiff},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Buf(tt.buf)
			if err != nil {
				t.Fatalf("Buf: %v", err)
			}
			if got != tt.want {
				t.Fatalf("Buf = %s, want %s", got, tt.want)
			}
			got, err = Scan(bytes.NewReader(tt.buf))
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			if got != tt.want {
				t.Fatalf("Scan = %s, want %s", got, tt.want)
			}
		})
	}
}
