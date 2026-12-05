//go:build linux && amd64

package phash

import (
	"errors"
	"image"
	"image/jpeg"
	"math"
	"math/rand"
	"os"
	"testing"

	"github.com/nfnt/resize"

	"github.com/evanoberholster/imagemeta/imagehash/internal/asm"
)

func TestGreyPixels(t *testing.T) {
	f, err := os.Open("../../../assets/JPEG.jpg")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err = f.Close(); err != nil {
			t.Error(err)
		}
	}()
	img, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	img = resize.Resize(64, 64, img, resize.Bilinear)

	var size image.Point
	if img != nil {
		size = img.Bounds().Size()
	}
	if size.X != size.Y && size.X != 64 {
		err = errors.New("error image size incompatible. PHash requires 64x64 image")
		t.Error(err)
		return
	}
	pixels := make([]float32, 64*64)
	pixels2 := make([]float32, 64*64)
	for i := 0; i < len(pixels); i++ {
		pixels[i] = rand.Float32()
	}
	copy(pixels2, pixels)

	yCbCr, ok := img.(*image.YCbCr)
	if !ok {
		t.Fatalf("unexpected image type %T", img)
	}
	AsmYCbCrToGray(yCbCr, pixels)

	yCbCrToGray(yCbCr, pixels2)

	for i := 0; i < len(pixels); i++ {
		if math.Abs(float64((pixels2)[i])-float64((pixels)[i])) > 2.0 {
			t.Error("error", i)
			t.Error("ASM:\t", (pixels)[i:i+64])
			t.Error("FN:\t", (pixels2)[i:i+64])
			break
		}
	}
}

func TestDCT2DHash64(t *testing.T) {
	source := make([]float32, 4096)
	input := make([]float32, len(source))
	input2 := make([]float32, len(source))
	for i := 0; i < len(source); i++ {
		source[i] = rand.Float32()
	}

	copy(input, source)
	fl := asm.DCT2DHash64(input)

	copy(input2, source)
	flattens := DCT2DHash64(input2)

	for i := 0; i < len(source); i++ {
		if input[i] != input2[i] {
			t.Error("error", i)
			t.Error(input[i:64])
			t.Error(input2[i:64])
			break
		}
	}
	for i := 0; i < len(flattens); i++ {
		if flattens[i] != fl[i] {
			t.Error("error", i)
			t.Error(flattens[:64])
			t.Error(fl[:64])
			break
		}
	}
}

func TestDCTHash256(t *testing.T) {
	source := make([]float32, 256)
	input := make([]float32, len(source))
	input2 := make([]float32, len(source))
	for i := 0; i < len(source); i++ {
		source[i] = float32(i)
		//source[i] = rand.Float32()
	}

	copy(input, source)
	asm.ForwardDCT256(input)

	copy(input2, source)
	forwardDCT256(input2)

	for i := 0; i < len(source); i++ {
		if input[i] != input2[i] {
			t.Error("error", i)
			t.Error(input[i:])
			t.Error(input2[i:])
			break
		}
	}
}
func TestDCTHash64(t *testing.T) {
	source := make([]float32, 64)
	input := make([]float32, len(source))
	input2 := make([]float32, len(source))
	for i := 0; i < len(source); i++ {
		source[i] = rand.Float32()
	}

	copy(input, source)
	asm.ForwardDCT64(input)

	copy(input2, source)
	forwardDCT64(input2)

	for i := 0; i < len(source); i++ {
		if input[i] != input2[i] {
			t.Error("error", i)
			t.Error(input[i:64])
			t.Error(input2[i:64])
			break
		}
	}
}

func BenchmarkDCT2DHash64(b *testing.B) {
	source := make([]float32, 4096)
	for i := 0; i < len(source); i++ {
		source[i] = rand.Float32()
	}
	input := make([]float32, len(source))

	b.Run("ASM", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			copy(input, source)
			asm.DCT2DHash64(input)
		}
	})
	FlagUseASM = false
	b.Run("FN", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			copy(input, source)
			DCT2DHash64(input)
		}
	})
}

func BenchmarkGreyPixels(b *testing.B) {
	f, err := os.Open("../../../assets/JPEG.jpg")
	if err != nil {
		b.Fatal(err)
	}
	img, err := jpeg.Decode(f)
	if err != nil {
		b.Fatal(err)
	}
	img = resize.Resize(64, 64, img, resize.Bilinear)
	yCbCr, ok := img.(*image.YCbCr)
	if !ok {
		b.Fatalf("unexpected image type %T", img)
	}

	pixels := make([]float32, 64*64)
	pixels2 := make([]float32, 64*64)
	for i := 0; i < len(pixels); i++ {
		pixels[i] = rand.Float32()
	}
	copy(pixels2, pixels)

	b.Run("FN", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			yCbCrToGray(yCbCr, pixels2)
		}
	})

	b.Run("ASM", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			AsmYCbCrToGray(yCbCr, pixels2)
		}
	})
}
