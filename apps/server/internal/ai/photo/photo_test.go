package photo

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"simo/server/internal/apperr"
)

// makeCornerImage creates an image with white background and a bright red block
// in the corner (rx, ry) of size block x block.
func makeCornerImage(w, h, rx, ry, block int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	for y := ry; y < ry+block && y < h; y++ {
		for x := rx; x < rx+block && x < w; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	return img
}

// withExifOrientation injects a minimal APP1 EXIF segment with the given
// orientation (1..8) and a dummy GPS tag right after the JPEG SOI marker.
func withExifOrientation(t *testing.T, jpg []byte, orientation uint16, littleEndian bool) []byte {
	t.Helper()
	var order binary.ByteOrder = binary.BigEndian
	endianTag := []byte("MM")
	if littleEndian {
		order = binary.LittleEndian
		endianTag = []byte("II")
	}

	var tiff bytes.Buffer
	tiff.Write(endianTag)
	_ = binary.Write(&tiff, order, uint16(42))
	_ = binary.Write(&tiff, order, uint32(8)) // IFD0 offset

	// 2 entries: Orientation (0x0112) and GPSInfoIFDPointer (0x8825)
	_ = binary.Write(&tiff, order, uint16(2))
	// Entry 1: Orientation
	_ = binary.Write(&tiff, order, uint16(0x0112))
	_ = binary.Write(&tiff, order, uint16(3)) // SHORT
	_ = binary.Write(&tiff, order, uint32(1))
	_ = binary.Write(&tiff, order, orientation)
	_ = binary.Write(&tiff, order, uint16(0))
	// Entry 2: GPS pointer (dummy)
	_ = binary.Write(&tiff, order, uint16(0x8825))
	_ = binary.Write(&tiff, order, uint16(4)) // LONG
	_ = binary.Write(&tiff, order, uint32(1))
	_ = binary.Write(&tiff, order, uint32(0))
	// Next IFD offset
	_ = binary.Write(&tiff, order, uint32(0))

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	var out bytes.Buffer
	out.Write(jpg[:2]) // SOI
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(payload)+2))
	out.Write(payload)
	out.Write(jpg[2:])
	return out.Bytes()
}

func hasAPP1(data []byte) bool {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return false
	}
	pos := 2
	for pos < len(data) {
		if data[pos] != 0xFF {
			return false
		}
		for pos < len(data) && data[pos] == 0xFF {
			pos++
		}
		if pos >= len(data) {
			return false
		}
		marker := data[pos]
		pos++
		if marker == 0xD9 || marker == 0xDA {
			return false
		}
		if (marker >= 0xD0 && marker <= 0xD8) || marker == 0x01 {
			continue
		}
		if pos+2 > len(data) {
			return false
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if marker == 0xE1 {
			return true
		}
		pos += segLen
	}
	return false
}

func isReddish(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r > 0xA000 && g < 0x5000 && b < 0x5000
}

func TestCleanAllEightOrientationsAndStripsEXIF(t *testing.T) {
	// Upright target: width=64, height=48, red block at top-left (0..15, 0..15).
	const uw, uh, blk = 64, 48, 16
	cases := []struct {
		orient uint16
		w, h   int
		rx, ry int
		le     bool
	}{
		{1, uw, uh, 0, 0, false},
		{2, uw, uh, uw - blk, 0, true},
		{3, uw, uh, uw - blk, uh - blk, false},
		{4, uw, uh, 0, uh - blk, true},
		{5, uh, uw, 0, 0, false},
		{6, uh, uw, 0, uw - blk, true},
		{7, uh, uw, uh - blk, uw - blk, false},
		{8, uh, uw, uh - blk, 0, true},
	}

	for _, tc := range cases {
		var raw bytes.Buffer
		img := makeCornerImage(tc.w, tc.h, tc.rx, tc.ry, blk)
		if err := jpeg.Encode(&raw, img, &jpeg.Options{Quality: 95}); err != nil {
			t.Fatalf("encode: %v", err)
		}
		withExif := withExifOrientation(t, raw.Bytes(), tc.orient, tc.le)
		if !hasAPP1(withExif) {
			t.Fatalf("orient %d: expected APP1 in test input", tc.orient)
		}

		cleaned, err := Clean(context.Background(), withExif)
		if err != nil {
			t.Fatalf("orient %d: Clean error: %v", tc.orient, err)
		}
		if hasAPP1(cleaned) {
			t.Fatalf("orient %d: APP1/EXIF was not stripped", tc.orient)
		}

		out, _, err := image.Decode(bytes.NewReader(cleaned))
		if err != nil {
			t.Fatalf("orient %d: decode output: %v", tc.orient, err)
		}
		if out.Bounds().Dx() != uw || out.Bounds().Dy() != uh {
			t.Fatalf("orient %d: dims = %dx%d, want %dx%d", tc.orient, out.Bounds().Dx(), out.Bounds().Dy(), uw, uh)
		}
		if !isReddish(out.At(4, 4)) {
			t.Fatalf("orient %d: top-left pixel is %v, expected red", tc.orient, out.At(4, 4))
		}
	}
}

func TestCleanTransparentPNGFlattenedToWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	// All pixels fully transparent by default.
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	cleaned, err := Clean(context.Background(), buf.Bytes())
	if err != nil {
		t.Fatalf("Clean error: %v", err)
	}
	out, format, err := image.Decode(bytes.NewReader(cleaned))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if format != "jpeg" {
		t.Fatalf("format = %q, want jpeg", format)
	}
	r, g, b, _ := out.At(8, 8).RGBA()
	if r < 0xF000 || g < 0xF000 || b < 0xF000 {
		t.Fatalf("expected white pixel, got %d,%d,%d", r, g, b)
	}
}

func TestCleanRejectsTooManyPixels(t *testing.T) {
	// 3000 x 2000 = 6,000,000 pixels > 5,000,000, compresses to tiny PNG.
	img := image.NewPaletted(image.Rect(0, 0, 3000, 2000), color.Palette{color.White})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode: %v", err)
	}
	if buf.Len() > MaxBytes {
		t.Fatalf("test png unexpectedly large: %d", buf.Len())
	}
	_, err := Clean(context.Background(), buf.Bytes())
	if !apperr.Is(err, apperr.ValidationFailed) {
		t.Fatalf("err = %v, want VALIDATION_FAILED", err)
	}
}

func TestCleanRejectsGarbageAndOversized(t *testing.T) {
	if _, err := Clean(context.Background(), []byte("not an image")); !apperr.Is(err, apperr.ValidationFailed) {
		t.Fatalf("garbage err = %v, want VALIDATION_FAILED", err)
	}
	if _, err := Clean(context.Background(), make([]byte, MaxBytes+1)); !apperr.Is(err, apperr.ValidationFailed) {
		t.Fatalf("oversized err = %v, want VALIDATION_FAILED", err)
	}
}
