package photo

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"path"
	"strings"

	_ "golang.org/x/image/webp"
)

const jpegQuality = 85

var extFormat = map[string]string{
	".jpg":  "jpeg",
	".png":  "png",
	".webp": "webp",
}

func formatForKey(mediaKey string) (string, error) {
	if _, err := tmpKeyFor(mediaKey); err != nil {
		return "", err
	}
	format, ok := extFormat[strings.ToLower(path.Ext(mediaKey))]
	if !ok {
		return "", ErrBadPhoto
	}
	return format, nil
}

// validateAndDecode verifies byte size, header dimensions (blocking decompression
// bombs before allocating pixels), and full image decoding against wantFormat.
func validateAndDecode(raw []byte, wantFormat string) (image.Image, error) {
	if len(raw) < 1 || len(raw) > MaxBytes {
		return nil, ErrBadPhoto
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || format != wantFormat {
		return nil, ErrBadPhoto
	}
	if cfg.Width < 1 || cfg.Height < 1 ||
		cfg.Width > MaxDimension || cfg.Height > MaxDimension ||
		int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, ErrBadPhoto
	}
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil || format != wantFormat {
		return nil, ErrBadPhoto
	}
	return img, nil
}

// sanitizeImage decodes raw image bytes, applies JPEG EXIF orientation so portrait
// smartphone photos stay upright, and re-encodes into clean bytes without metadata.
func sanitizeImage(raw []byte, wantFormat string) ([]byte, string, error) {
	img, err := validateAndDecode(raw, wantFormat)
	if err != nil {
		return nil, "", err
	}
	if wantFormat == "jpeg" {
		img = applyOrientation(img, jpegOrientation(raw))
	}

	var buf bytes.Buffer
	switch wantFormat {
	case "jpeg":
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return nil, "", ErrBadPhoto
		}
		return buf.Bytes(), "image/jpeg", nil
	case "png":
		if err := png.Encode(&buf, img); err != nil {
			return nil, "", ErrBadPhoto
		}
		return buf.Bytes(), "image/png", nil
	case "webp":
		if isOpaque(img) {
			if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
				return nil, "", ErrBadPhoto
			}
			return buf.Bytes(), "image/jpeg", nil
		}
		if err := png.Encode(&buf, img); err != nil {
			return nil, "", ErrBadPhoto
		}
		return buf.Bytes(), "image/png", nil
	default:
		return nil, "", ErrBadPhoto
	}
}

func isOpaque(img image.Image) bool {
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0xffff {
				return false
			}
		}
	}
	return true
}

// jpegOrientation reads EXIF tag 0x0112 (Orientation, 1..8) from the first APP1
// Exif segment. Missing or malformed EXIF returns 1 (no transform).
func jpegOrientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(raw) {
		if raw[i] != 0xFF {
			return 1
		}
		for i < len(raw) && raw[i] == 0xFF {
			i++
		}
		if i >= len(raw) {
			return 1
		}
		marker := raw[i]
		i++
		if marker == 0xDA || marker == 0xD9 { // SOS or EOI
			return 1
		}
		if marker == 0x00 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if i+2 > len(raw) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(raw[i : i+2]))
		if segLen < 2 || i+segLen > len(raw) {
			return 1
		}
		seg := raw[i+2 : i+segLen]
		if marker == 0xE1 && len(seg) > 6 && string(seg[:6]) == "Exif\x00\x00" {
			return parseTIFFOrientation(seg[6:])
		}
		i += segLen
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifdOffset := int(bo.Uint32(tiff[4:8]))
	if ifdOffset < 8 || ifdOffset+2 > len(tiff) {
		return 1
	}
	count := int(bo.Uint16(tiff[ifdOffset : ifdOffset+2]))
	pos := ifdOffset + 2
	for range count {
		if pos+12 > len(tiff) {
			return 1
		}
		tag := bo.Uint16(tiff[pos : pos+2])
		typ := bo.Uint16(tiff[pos+2 : pos+4])
		num := bo.Uint32(tiff[pos+4 : pos+8])
		if tag == 0x0112 && typ == 3 && num == 1 {
			if v := int(bo.Uint16(tiff[pos+8 : pos+10])); v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
		pos += 12
	}
	return 1
}

func applyOrientation(src image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dstW, dstH := w, h
	if orientation >= 5 {
		dstW, dstH = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	for dy := range dstH {
		for dx := range dstW {
			var sx, sy int
			switch orientation {
			case 2: // flip horizontal
				sx, sy = w-1-dx, dy
			case 3: // rotate 180°
				sx, sy = w-1-dx, h-1-dy
			case 4: // flip vertical
				sx, sy = dx, h-1-dy
			case 5: // transpose
				sx, sy = dy, dx
			case 6: // rotate 90° CW
				sx, sy = dy, h-1-dx
			case 7: // transverse
				sx, sy = w-1-dy, h-1-dx
			case 8: // rotate 270° CW
				sx, sy = w-1-dy, dx
			}
			dst.Set(dx, dy, src.At(b.Min.X+sx, b.Min.Y+sy))
		}
	}
	return dst
}
