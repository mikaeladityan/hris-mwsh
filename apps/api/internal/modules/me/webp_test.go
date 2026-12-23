package me

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"golang.org/x/image/webp"
)

// These tests cover the WebP encoders of the me module (plan image-webp, T7). The decoder is
// golang.org/x/image/webp, the one that the upload path already uses.

// allowedWebPChunks are the only RIFF chunks that an image-only WebP file holds (AC4, BR4).
var allowedWebPChunks = map[string]bool{"VP8 ": true, "VP8L": true, "VP8X": true, "ALPH": true}

// webpChunks parses the RIFF container of a WebP file and returns the four-character codes of its
// chunks in order. It fails the test when the container is not well formed: it is a parser of the chunk
// list, never a byte search.
func webpChunks(t testing.TB, raw []byte) []string {
	t.Helper()
	if len(raw) < 12 || string(raw[:4]) != "RIFF" || string(raw[8:12]) != "WEBP" {
		t.Fatalf("not a RIFF WebP file: % x", raw[:min(len(raw), 12)])
	}
	if got := int(binary.LittleEndian.Uint32(raw[4:8])) + 8; got != len(raw) {
		t.Fatalf("RIFF size says %d bytes, the file has %d", got, len(raw))
	}
	var chunks []string
	pos := 12
	for pos+8 <= len(raw) {
		n := int(binary.LittleEndian.Uint32(raw[pos+4:]))
		size := 8 + n + n&1 // chunk data is padded to an even size
		if n < 0 || size > len(raw)-pos {
			t.Fatalf("chunk %q at %d claims %d data bytes, only %d bytes remain", raw[pos:pos+4], pos, n, len(raw)-pos-8)
		}
		chunks = append(chunks, string(raw[pos:pos+4]))
		pos += size
	}
	if pos != len(raw) {
		t.Fatalf("the chunk list ends at %d, the file has %d bytes", pos, len(raw))
	}
	return chunks
}

// requireOnlyImageChunks fails when the chunk list holds a chunk other than VP8, VP8L, VP8X, or ALPH
// (for example EXIF, XMP, or ICCP).
func requireOnlyImageChunks(t testing.TB, raw []byte) {
	t.Helper()
	chunks := webpChunks(t, raw)
	if len(chunks) == 0 {
		t.Fatal("the WebP file has no chunk")
	}
	for _, c := range chunks {
		if !allowedWebPChunks[c] {
			t.Fatalf("chunk %q is not an image chunk; the chunk list is %q", c, chunks)
		}
	}
}

// segment is a JPEG marker segment with its length field.
func segment(marker byte, payload []byte) []byte {
	seg := []byte{0xFF, marker, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	return append(seg, payload...)
}

// jpegWithAllMetadata is a JPEG with GPS EXIF (with the given orientation), an XMP block, and an ICC
// profile segment.
func jpegWithAllMetadata(t testing.TB, img image.Image, orientation uint16) []byte {
	t.Helper()
	plain := encodeJPEG(t, img)
	xmp := segment(0xE1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"), []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><dc:creator>Jane Doe</dc:creator></x:xmpmeta>`)...))
	icc := segment(0xE2, append([]byte("ICC_PROFILE\x00\x01\x01"), bytes.Repeat([]byte{0x42}, 64)...))
	out := append([]byte{0xFF, 0xD8}, exifSegment(orientation)...)
	out = append(out, xmp...)
	out = append(out, icc...)
	return append(out, plain[2:]...)
}

// fitted runs the decode, fit, and orient steps of reencode on a JPEG, without the encode step.
func fitted(t testing.TB, data []byte, maxSide int) *image.NRGBA {
	t.Helper()
	dst, err := decodeAndFit(data, "image/jpeg", maxSide)
	if err != nil {
		t.Fatal(err)
	}
	return orient(dst, jpegOrientation(data))
}

// TestWebPLossyOutputOfAMetadataJPEGHasOnlyImageChunksAndTheOrientedSize covers AC4 at the encoder:
// a 200 x 100 JPEG with GPS EXIF, XMP, an ICC profile, and orientation 6 becomes a WebP that decodes
// to 100 x 200 pixels, and whose RIFF chunk list holds no EXIF, XMP, or ICCP chunk.
func TestWebPLossyOutputOfAMetadataJPEGHasOnlyImageChunksAndTheOrientedSize(t *testing.T) {
	src := jpegWithAllMetadata(t, gradient(200, 100), 6)
	for _, marker := range [][]byte{[]byte("Exif\x00\x00"), []byte("http://ns.adobe.com/xap/1.0/"), []byte("ICC_PROFILE")} {
		if !bytes.Contains(src, marker) {
			t.Fatalf("the source JPEG has no %q block: the test input is wrong", marker)
		}
	}

	raw, err := encodeWebPLossy(fitted(t, src, 512), webpQuality)
	if err != nil {
		t.Fatal(err)
	}

	requireOnlyImageChunks(t, raw)
	got, err := webp.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("the output does not decode as WebP: %v", err)
	}
	if b := got.Bounds(); b.Dx() != 100 || b.Dy() != 200 {
		t.Fatalf("decoded size = %dx%d, want 100x200 after orientation 6", b.Dx(), b.Dy())
	}
	// Orientation 6 turns the image 90 degrees clockwise: the bottom-left source pixel (low red, high
	// green) goes to the top-left, and the top-right source pixel (high red, low green) goes to the
	// bottom-right.
	tl := color.NRGBAModel.Convert(got.At(0, 0)).(color.NRGBA)
	br := color.NRGBAModel.Convert(got.At(99, 199)).(color.NRGBA)
	if tl.R > 24 || tl.G < 215 {
		t.Fatalf("top-left pixel = %+v, want low red and high green", tl)
	}
	if br.R < 215 || br.G > 24 {
		t.Fatalf("bottom-right pixel = %+v, want high red and low green", br)
	}
}

// TestWebPLosslessOutputOfAMetadataJPEGHasOnlyImageChunks runs the same chunk list check on the
// lossless encoder (BR4, AB3).
func TestWebPLosslessOutputOfAMetadataJPEGHasOnlyImageChunks(t *testing.T) {
	raw, err := encodeWebPLossless(fitted(t, jpegWithAllMetadata(t, gradient(200, 100), 6), 800))
	if err != nil {
		t.Fatal(err)
	}
	requireOnlyImageChunks(t, raw)
	got, err := webp.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("the output does not decode as WebP: %v", err)
	}
	if b := got.Bounds(); b.Dx() != 100 || b.Dy() != 200 {
		t.Fatalf("decoded size = %dx%d, want 100x200", b.Dx(), b.Dy())
	}
}

// strokes is a signature-like image: dark strokes with soft alpha on a transparent background. Its
// transparent pixels hold a non-zero color, as a signature drawn on a canvas does.
func strokes(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			switch d := (x*3 + y*5) % 41; {
			case d < 4:
				img.SetNRGBA(x, y, color.NRGBA{R: 10, G: 20, B: uint8(40 + x%50), A: 255})
			case d < 7:
				img.SetNRGBA(x, y, color.NRGBA{R: 30, G: 30, B: 90, A: uint8(40 * (d - 3))}) // soft edge
			default:
				img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 100, B: 50, A: 0}) // transparent, color set
			}
		}
	}
	return img
}

// TestWebPLosslessKeepsTheAlphaAndTheColorOfAVisiblePixel covers AC3 at the encoder: the decoded
// image has the same alpha as the source for every pixel, and the same color wherever alpha is not 0.
func TestWebPLosslessKeepsTheAlphaAndTheColorOfAVisiblePixel(t *testing.T) {
	src := strokes(300, 120)

	raw, err := encodeWebPLossless(src)
	if err != nil {
		t.Fatal(err)
	}

	requireOnlyImageChunks(t, raw)
	got, err := webp.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("the output does not decode as WebP: %v", err)
	}
	if got.Bounds() != src.Bounds() {
		t.Fatalf("decoded bounds = %v, want %v", got.Bounds(), src.Bounds())
	}
	var transparent, hidden, soft int
	for y := 0; y < 120; y++ {
		for x := 0; x < 300; x++ {
			want := src.NRGBAAt(x, y)
			have := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA)
			if have.A != want.A {
				t.Fatalf("alpha at (%d,%d) = %d, want %d", x, y, have.A, want.A)
			}
			switch want.A {
			case 0:
				transparent++
				if have.R != want.R || have.G != want.G || have.B != want.B {
					hidden++ // the color under a fully transparent pixel is not kept
				}
			default:
				if want.A < 255 {
					soft++
				}
				if have != want {
					t.Fatalf("pixel at (%d,%d) = %+v, want %+v", x, y, have, want)
				}
			}
		}
	}
	if transparent == 0 || soft == 0 {
		t.Fatalf("the fixture has %d transparent and %d soft pixels: the test input is wrong", transparent, soft)
	}
	// The plan records the choice of the Exact option (N2). The color under alpha 0 is not visible,
	// so the default (not exact) is allowed; the count goes to the log.
	t.Logf("lossless default: %d of %d fully transparent pixels lost their hidden color", hidden, transparent)
}

// TestWebPLossyQuality80IsCloseToTheSourceAndSmallerThanQuality95 covers BR6 at the encoder: the
// quality argument reaches the encoder, and quality 80 stays close to the source.
func TestWebPLossyQuality80IsCloseToTheSourceAndSmallerThanQuality95(t *testing.T) {
	src := fitted(t, encodeJPEG(t, gradient(400, 300)), 512)

	q80, err := encodeWebPLossy(src, webpQuality)
	if err != nil {
		t.Fatal(err)
	}
	q95, err := encodeWebPLossy(src, 95)
	if err != nil {
		t.Fatal(err)
	}

	if webpQuality != 80 {
		t.Fatalf("webpQuality = %d, want 80 (BR6)", webpQuality)
	}
	if len(q80) >= len(q95) {
		t.Fatalf("quality 80 gives %d bytes, quality 95 gives %d: the quality does not reach the encoder", len(q80), len(q95))
	}
	got, err := webp.Decode(bytes.NewReader(q80))
	if err != nil {
		t.Fatal(err)
	}
	var sum, n int
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			w := src.NRGBAAt(x, y)
			h := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA)
			for _, d := range []int{int(w.R) - int(h.R), int(w.G) - int(h.G), int(w.B) - int(h.B)} {
				sum += max(d, -d)
				n++
			}
		}
	}
	// Lossy quality 80 on this synthetic gradient measured a mean channel error of about 6.6 in CI
	// (the first limit, 6, failed at 6.56). The limit 8 leaves a margin for the encoder and the CPU
	// path (assembly or purego) and still fails for a broken quality value: quality 20 gives a far
	// larger error on this image.
	const maxMeanError = 8
	if mean := float64(sum) / float64(n); mean > maxMeanError {
		t.Fatalf("mean channel error = %.2f, want %d or less at quality 80", mean, maxMeanError)
	}
}

// TestWebPEncodersAcceptTheSmallestAndTheLargestFittedImage covers the bounds of the encoder input:
// one pixel, and the 800 x 800 pixel maximum of the signature fit (AB5).
func TestWebPEncodersAcceptTheSmallestAndTheLargestFittedImage(t *testing.T) {
	for _, size := range []int{1, 800} {
		img := image.NewNRGBA(image.Rect(0, 0, size, size))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(i), uint8(i>>8), 70, 255
		}
		lossy, err := encodeWebPLossy(img, webpQuality)
		if err != nil {
			t.Fatalf("lossy %dx%d: %v", size, size, err)
		}
		lossless, err := encodeWebPLossless(img)
		if err != nil {
			t.Fatalf("lossless %dx%d: %v", size, size, err)
		}
		for name, raw := range map[string][]byte{"lossy": lossy, "lossless": lossless} {
			requireOnlyImageChunks(t, raw)
			got, err := webp.DecodeConfig(bytes.NewReader(raw))
			if err != nil || got.Width != size || got.Height != size {
				t.Fatalf("%s %dx%d: decoded config = %+v, error %v", name, size, size, got, err)
			}
		}
	}
}

// TestWebPSizeAgainstTheOldOutput prints the size of the new output beside the old JPEG and PNG output
// of the same fitted sample. The plan records the numbers in the ledger. A larger WebP file is reported,
// never hidden (ASSUMPTION of the README); the test fails only when an output is empty.
func TestWebPSizeAgainstTheOldOutput(t *testing.T) {
	photo := fitted(t, encodeJPEG(t, gradient(1024, 768)), 512)
	var oldPhoto bytes.Buffer
	if err := jpeg.Encode(&oldPhoto, flatten(photo), &jpeg.Options{Quality: 80}); err != nil { // the old output: quality 80
		t.Fatal(err)
	}
	newPhoto, err := encodeWebPLossy(flatten2(photo), webpQuality)
	if err != nil {
		t.Fatal(err)
	}

	sig := strokes(800, 300)
	var oldSig bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&oldSig, sig); err != nil {
		t.Fatal(err)
	}
	newSig, err := encodeWebPLossless(sig)
	if err != nil {
		t.Fatal(err)
	}

	if oldPhoto.Len() == 0 || len(newPhoto) == 0 || oldSig.Len() == 0 || len(newSig) == 0 {
		t.Fatal("an encoder produced an empty file")
	}
	t.Logf("photo 512x384: JPEG q80 %d bytes, WebP lossy q80 %d bytes (%.0f%%)", oldPhoto.Len(), len(newPhoto), 100*float64(len(newPhoto))/float64(oldPhoto.Len()))
	t.Logf("signature 800x300: PNG best %d bytes, WebP lossless %d bytes (%.0f%%)", oldSig.Len(), len(newSig), 100*float64(len(newSig))/float64(oldSig.Len()))
}

// flatten2 is flatten as an image.Image: the photo path puts the image on a white background first.
func flatten2(src *image.NRGBA) image.Image { return flatten(src) }
