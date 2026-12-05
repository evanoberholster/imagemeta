package exif

import (
	"testing"

	"github.com/evanoberholster/imagemeta/meta/exif/makernote"
	metalog "github.com/evanoberholster/imagemeta/meta/logging"
	"github.com/evanoberholster/imagemeta/meta/utils"
)

func TestParseMakerNoteTIFFPrefix(t *testing.T) {
	t.Parallel()

	tiffLE := [8]byte{'I', 'I', '*', 0, 8, 0, 0, 0}
	bo, off, ok := parseMakerNoteTIFFPrefix(tiffLE[:])
	if !ok {
		t.Fatal("parseMakerNoteTIFFPrefix returned ok=false for valid TIFF header")
	}
	if bo != utils.LittleEndian {
		t.Fatalf("byteOrder = %v, want %v", bo, utils.LittleEndian)
	}
	if off != 8 {
		t.Fatalf("ifdRelOffset = %d, want 8", off)
	}

	canonPrefix := [8]byte{'C', 'a', 'n', 'o', 'n', 0, 0, 0}
	if _, _, ok = parseMakerNoteTIFFPrefix(canonPrefix[:]); ok {
		t.Fatal("parseMakerNoteTIFFPrefix returned ok=true for non-TIFF prefix")
	}
}

func TestIsCanonMakerNotePrefix(t *testing.T) {
	t.Parallel()

	if !isCanonMakerNotePrefix([]byte{'C', 'a', 'n', 'o', 'n', 0, 0, 0}) {
		t.Fatal("isCanonMakerNotePrefix returned false for Canon prefix")
	}
	if isCanonMakerNotePrefix([]byte{'I', 'I', '*', 0, 8, 0, 0, 0}) {
		t.Fatal("isCanonMakerNotePrefix returned true for TIFF header")
	}
}

func TestMakerNoteAccessorsLazyAllocation(t *testing.T) {
	t.Parallel()

	r := NewReader(metalog.GetLogger())
	defer r.Close()

	info := r.Exif.MakerNote
	if info.Apple != nil || info.Canon != nil || info.Nikon != nil {
		t.Fatal("makerNoteInfo() should not eagerly allocate vendor maker-note structs")
	}

	r.Exif.MakerNote = makernote.Info{}
	apple := r.appleMakerNote()
	if apple == nil {
		t.Fatal("appleMakerNote() = nil")
	}
	info = r.Exif.MakerNote
	if info.Apple != apple {
		t.Fatal("appleMakerNote() did not allocate Apple maker-note")
	}
	if info.Canon != nil || info.Nikon != nil {
		t.Fatal("appleMakerNote() should only allocate Apple maker-note")
	}

	r.Exif.MakerNote = makernote.Info{}
	nikon := r.nikonMakerNote()
	if nikon == nil {
		t.Fatal("nikonMakerNote() = nil")
	}
	info = r.Exif.MakerNote
	if info.Nikon != nikon {
		t.Fatal("nikonMakerNote() did not allocate Nikon maker-note")
	}
	if info.Apple != nil || info.Canon != nil {
		t.Fatal("nikonMakerNote() should only allocate Nikon maker-note")
	}
}
