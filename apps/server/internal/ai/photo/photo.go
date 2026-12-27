// Package photo validates, decodes, orients, and strips metadata from receipt photos.
package photo

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png" // Register PNG decoder for image.DecodeConfig and image.Decode.

	"simo/server/internal/apperr"
)

const (
	// MaxBytes is the maximum raw photo size accepted by the server.
	MaxBytes = 4 << 20
	// MaxPixels is the maximum pixel count allowed before full image decoding.
	MaxPixels = 5_000_000
	// jpegQuality is the output quality used when re-encoding cleaned photos.
	jpegQuality = 85
)

// decodeSlot limits full image decoding to one photo at a time to stay within
// the server's memory budget.
var decodeSlot = make(chan struct{}, 1)

// Clean decodes a JPEG or PNG, turns it upright, composites transparency onto
// white, and returns it as a JPEG without metadata.
func Clean(ctx context.Context, data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, apperr.Invalid("image", "INVALID")
	}
	if len(data) > MaxBytes {
		return nil, apperr.Invalid("image", "TOO_LARGE")
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, apperr.Invalid("image", "INVALID")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, apperr.Invalid("image", "TOO_LARGE")
	}

	select {
	case decodeSlot <- struct{}{}:
		defer func() { <-decodeSlot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, apperr.Invalid("image", "INVALID")
	}

	if format == "png" {
		img = flattenWhite(img)
	} else if orientation := exifOrientation(data); orientation > 1 {
		img = applyOrientation(img, orientation)
	}

	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, apperr.Invalid("image", "INVALID")
	}
	return out.Bytes(), nil
}

// flattenWhite draws src onto an opaque white RGBA canvas so transparent PNG
// areas remain legible after JPEG encoding.
func flattenWhite(src image.Image) image.Image {
	bounds := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, bounds.Min, draw.Over)
	return dst
}

// exifOrientation parses the EXIF orientation tag (0x0112) from a JPEG's APP1
// segment. It returns 1 when the tag is absent or malformed.
func exifOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	pos := 2
	for pos < len(data) {
		if data[pos] != 0xFF {
			return 1
		}
		for pos < len(data) && data[pos] == 0xFF {
			pos++
		}
		if pos >= len(data) {
			return 1
		}
		marker := data[pos]
		pos++
		if marker == 0xD9 || marker == 0xDA {
			return 1
		}
		if (marker >= 0xD0 && marker <= 0xD8) || marker == 0x01 {
			continue
		}
		if pos+2 > len(data) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(data) {
			return 1
		}
		payload := data[pos+2 : pos+segLen]
		pos += segLen

		if marker == 0xE1 && len(payload) >= 14 && bytes.Equal(payload[:6], []byte("Exif\x00\x00")) {
			if orient := parseTIFFOrientation(payload[6:]); orient >= 1 && orient <= 8 {
				return orient
			}
			return 1
		}
	}
	return 1
}

// parseTIFFOrientation reads tag 0x0112 from IFD0 inside a TIFF header block.
func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifdOffset := int(order.Uint32(tiff[4:8]))
	if ifdOffset < 8 || ifdOffset+2 > len(tiff) {
		return 1
	}
	count := int(order.Uint16(tiff[ifdOffset : ifdOffset+2]))
	entryPos := ifdOffset + 2
	for i := 0; i < count; i++ {
		if entryPos+12 > len(tiff) {
			return 1
		}
		tag := order.Uint16(tiff[entryPos : entryPos+2])
		if tag == 0x0112 {
			typ := order.Uint16(tiff[entryPos+2 : entryPos+4])
			cnt := order.Uint32(tiff[entryPos+4 : entryPos+8])
			if typ == 3 && cnt == 1 {
				val := int(order.Uint16(tiff[entryPos+8 : entryPos+10]))
				if val >= 1 && val <= 8 {
					return val
				}
			}
			return 1
		}
		entryPos += 12
	}
	return 1
}

// applyOrientation transforms src according to EXIF orientation values 2 through 8.
func applyOrientation(src image.Image, orientation int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	var dst *image.RGBA
	if orientation >= 5 {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	} else {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.At(b.Min.X+x, b.Min.Y+y)
			switch orientation {
			case 2:
				dst.Set(w-1-x, y, c)
			case 3:
				dst.Set(w-1-x, h-1-y, c)
			case 4:
				dst.Set(x, h-1-y, c)
			case 5:
				dst.Set(y, x, c)
			case 6:
				dst.Set(h-1-y, x, c)
			case 7:
				dst.Set(h-1-y, w-1-x, c)
			case 8:
				dst.Set(y, w-1-x, c)
			default:
				dst.Set(x, y, c)
			}
		}
	}
	return dst
}
