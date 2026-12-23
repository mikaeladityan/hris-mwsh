package me

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// The TypeScript API ran every upload through sharp: rotate by the EXIF orientation, fit inside a
// square without enlarging, encode again. sharp drops all metadata, so the GPS location of a phone
// photo never reached storage. This file does the same: the output is a new encoding of the pixels
// and never holds a byte of the source metadata.

// outputFormat is the format of the stored object.
type outputFormat struct {
	contentType string
	ext         string
	// lossless selects the lossless encoder; the lossy encoder runs after a flatten on white.
	lossless bool
}

var (
	// formatWebPLossy is the output of a photo: lossy WebP at webpQuality, on a white background.
	formatWebPLossy = outputFormat{contentType: "image/webp", ext: "webp"}
	// formatWebPLossless is the output of a signature: lossless WebP, it keeps the transparency.
	formatWebPLossless = outputFormat{contentType: "image/webp", ext: "webp", lossless: true}
)

const (
	// maxPixels refuses an image that would need too much memory to decode (a decompression bomb).
	maxPixels = 40_000_000
	// maxDecodedBytes is the memory budget of one decode: width × height × bytes per pixel of the color
	// model. 16-bit PNG of 36 MP needs 288 MB under the pixel cap; this budget refuses it (S2-F3).
	maxDecodedBytes = 160 * mib
	// maxConcurrentDecodes is the number of decodes that run at once in the process.
	maxConcurrentDecodes = 2
)

// reencode decodes an image of an allowed type, applies the EXIF orientation of a JPEG, fits the
// result inside maxSide x maxSide pixels (never enlarges), and encodes it in the output format.
// A source that cannot be decoded gives errImageCorrupt.
func reencode(ctx context.Context, data []byte, declared string, maxSide int, out outputFormat) ([]byte, error) {
	cfg, err := imageConfig(data, declared)
	if err != nil {
		return nil, errImageCorrupt
	}
	if !withinDecodeBudget(cfg) {
		return nil, errImageDimensions
	}
	// The slot covers the decode and the fit: the full-size source lives until fit has copied it.
	release, err := acquireDecodeSlot(ctx)
	if err != nil {
		return nil, err
	}
	dst, err := decodeAndFit(data, declared, maxSide)
	release()
	if err != nil {
		return nil, errImageCorrupt
	}
	if declared == "image/jpeg" {
		dst = orient(dst, jpegOrientation(data))
	}
	var encoded []byte
	if out.lossless {
		encoded, err = encodeWebPLossless(dst)
	} else {
		encoded, err = encodeWebPLossy(flatten(dst), webpQuality)
	}
	if err != nil {
		return nil, errImageCorrupt
	}
	return encoded, nil
}

// imageConfig reads the header of a JPEG, PNG, or WebP: the dimensions and the color model, no pixels.
func imageConfig(data []byte, declared string) (image.Config, error) {
	switch declared {
	case "image/jpeg":
		return jpeg.DecodeConfig(bytes.NewReader(data))
	case "image/png":
		return png.DecodeConfig(bytes.NewReader(data))
	default:
		return webp.DecodeConfig(bytes.NewReader(data))
	}
}

// decodeAndFit decodes the pixels and fits them in the output square. The caller checked the header first.
func decodeAndFit(data []byte, declared string, maxSide int) (*image.NRGBA, error) {
	src, err := decodePixels(data, declared)
	if err != nil {
		return nil, err
	}
	return fit(src, maxSide), nil
}

// decodePixels reads the pixels of a JPEG, PNG, or WebP.
func decodePixels(data []byte, declared string) (image.Image, error) {
	switch declared {
	case "image/jpeg":
		return jpeg.Decode(bytes.NewReader(data))
	case "image/png":
		return png.Decode(bytes.NewReader(data))
	default:
		return webp.Decode(bytes.NewReader(data))
	}
}

// fit copies src into a new non-premultiplied image. It scales the copy down to fit inside
// maxSide x maxSide, keeps the ratio, and never enlarges.
func fit(src image.Image, maxSide int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxSide || h > maxSide {
		if w >= h {
			h, w = max(1, h*maxSide/w), maxSide
		} else {
			w, h = max(1, w*maxSide/h), maxSide
		}
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
		return dst
	}
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

// flatten puts an image on a white background, because JPEG has no alpha channel.
func flatten(src *image.NRGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Over)
	return dst
}

// orient applies an EXIF orientation (1 to 8) to an image that starts at (0, 0).
func orient(src *image.NRGBA, orientation int) *image.NRGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var nx, ny int
			switch orientation {
			case 2:
				nx, ny = w-1-x, y
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				nx, ny = x, h-1-y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			default: // 8
				nx, ny = y, w-1-x
			}
			dst.SetNRGBA(nx, ny, src.NRGBAAt(x, y))
		}
	}
	return dst
}

// jpegOrientation reads the orientation tag (0x0112) of the EXIF block of a JPEG. It returns 1
// (no change) when the file has no tag or the block is malformed.
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	pos := 2
	for pos+4 <= len(data) {
		if data[pos] != 0xFF {
			return 1
		}
		marker := data[pos+1]
		if marker == 0xFF { // fill byte
			pos++
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // start of scan or end of image: no more headers
			return 1
		}
		size := int(binary.BigEndian.Uint16(data[pos+2:]))
		if size < 2 || pos+2+size > len(data) {
			return 1
		}
		if marker == 0xE1 {
			if o := exifOrientation(data[pos+4 : pos+2+size]); o != 0 {
				return o
			}
		}
		pos += 2 + size
	}
	return 1
}

// exifOrientation reads the orientation from the payload of an APP1 segment. It returns 0 when
// the payload is not EXIF or has no valid orientation.
func exifOrientation(payload []byte) int {
	if !bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
		return 0
	}
	tiff := payload[6:]
	if len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	ifd := int(order.Uint32(tiff[4:]))
	if ifd < 8 || ifd+2 > len(tiff) {
		return 0
	}
	count := int(order.Uint16(tiff[ifd:]))
	for i := 0; i < count; i++ {
		entry := ifd + 2 + i*12
		if entry+12 > len(tiff) {
			return 0
		}
		if order.Uint16(tiff[entry:]) != 0x0112 {
			continue
		}
		if order.Uint16(tiff[entry+2:]) != 3 || order.Uint32(tiff[entry+4:]) != 1 { // one SHORT
			return 0
		}
		if o := int(order.Uint16(tiff[entry+8:])); o >= 1 && o <= 8 {
			return o
		}
		return 0
	}
	return 0
}

// bytesPerPixel is the memory one pixel needs after decode, by the color model of the header. A model
// this table does not know counts as 8 bytes (RGBA64): the safe side.
func bytesPerPixel(m color.Model) int64 {
	switch m {
	case color.GrayModel:
		return 1
	case color.Gray16Model:
		return 2
	case color.YCbCrModel:
		return 3
	case color.RGBAModel, color.NRGBAModel, color.CMYKModel:
		return 4
	default:
		if _, ok := m.(color.Palette); ok {
			return 1
		}
		return 8
	}
}

// withinDecodeBudget is true when the image has a size and both limits hold: at most maxPixels, and a
// decoded size (width × height × bytes per pixel) of at most maxDecodedBytes (S2-F3). The pixel check
// runs first, so the product below cannot overflow.
func withinDecodeBudget(cfg image.Config) bool {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return false
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if int64(cfg.Width) > maxPixels || int64(cfg.Height) > maxPixels || pixels > maxPixels {
		return false
	}
	return pixels*bytesPerPixel(cfg.ColorModel) <= maxDecodedBytes
}

// decodeSlots limits the decodes that run at once in this process (S2-F3).
var decodeSlots = make(chan struct{}, maxConcurrentDecodes)

// acquireDecodeSlot waits for a free decode slot and returns its release function. It leaves with the
// error of ctx when the request ends first.
func acquireDecodeSlot(ctx context.Context) (func(), error) {
	select {
	case decodeSlots <- struct{}{}:
		return func() { <-decodeSlots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
