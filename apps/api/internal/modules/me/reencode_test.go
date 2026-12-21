package me

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	_ "golang.org/x/image/webp" // registers the WebP decoder for image.Decode in these tests
)

// The TypeScript API ran every photo and signature through sharp: rotate by EXIF, resize inside a
// square, encode again, drop all metadata. These tests cover the Go version of that step.

// realWebP is a lossless WebP of 1x1 pixel.
func realWebP(t testing.TB) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// gradient is a w x h opaque image.
func gradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 255 / w), G: uint8(y * 255 / h), B: 90, A: 255})
		}
	}
	return img
}

func encodeJPEG(t testing.TB, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodePNG(t testing.TB, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// exifSegment is an APP1 segment with the orientation tag and a GPS block (latitude reference).
func exifSegment(orientation uint16) []byte {
	le := binary.LittleEndian
	tiff := []byte{'I', 'I', 42, 0, 8, 0, 0, 0}
	ifd0 := make([]byte, 2+2*12+4)
	le.PutUint16(ifd0[0:], 2)
	le.PutUint16(ifd0[2:], 0x0112) // Orientation
	le.PutUint16(ifd0[4:], 3)      // SHORT
	le.PutUint32(ifd0[6:], 1)
	le.PutUint16(ifd0[10:], orientation)
	le.PutUint16(ifd0[14:], 0x8825) // GPSInfo pointer
	le.PutUint16(ifd0[16:], 4)      // LONG
	le.PutUint32(ifd0[18:], 1)
	le.PutUint32(ifd0[22:], uint32(len(tiff)+len(ifd0))) // offset of the GPS IFD
	gps := make([]byte, 2+12+4)
	le.PutUint16(gps[0:], 1)
	le.PutUint16(gps[2:], 1) // GPSLatitudeRef
	le.PutUint16(gps[4:], 2) // ASCII
	le.PutUint32(gps[6:], 2)
	copy(gps[10:], "N\x00")
	payload := append([]byte("Exif\x00\x00"), tiff...)
	payload = append(payload, ifd0...)
	payload = append(payload, gps...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	return append(seg, payload...)
}

// withEXIF inserts an EXIF segment after the SOI marker of a JPEG.
func withEXIF(t testing.TB, data []byte, orientation uint16) []byte {
	t.Helper()
	if !bytes.HasPrefix(data, []byte{0xFF, 0xD8}) {
		t.Fatal("not a JPEG")
	}
	out := append([]byte{0xFF, 0xD8}, exifSegment(orientation)...)
	return append(out, data[2:]...)
}

// storedImage decodes the last stored object and returns its format.
func storedImage(t testing.TB, e *env) (img image.Image, format, key, contentType string, raw []byte) {
	t.Helper()
	key, raw, contentType = e.store.lastPut()
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("stored object %q does not decode: %v", key, err)
	}
	return img, format, key, contentType, raw
}

func TestUploadPhotoDropsTheEXIFBlockWithTheGPSLocation(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	src := withEXIF(t, encodeJPEG(t, gradient(40, 20)), 1)
	if !bytes.Contains(src, []byte("Exif")) {
		t.Fatal("fixture has no EXIF")
	}

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.jpg", "image/jpeg", src)), 200)

	_, _, _, _, raw := storedImage(t, e)
	if bytes.Contains(raw, []byte("Exif")) || bytes.Contains(raw, []byte{0xFF, 0xE1}) {
		t.Fatal("the stored photo still holds an EXIF APP1 segment")
	}
}

func TestUploadPhotoAppliesTheEXIFOrientation(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	src := withEXIF(t, encodeJPEG(t, gradient(40, 20)), 6)

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.jpg", "image/jpeg", src)), 200)

	img, _, _, _, _ := storedImage(t, e)
	if b := img.Bounds(); b.Dx() != 20 || b.Dy() != 40 {
		t.Fatalf("size = %dx%d, want 20x40 (orientation 6 swaps width and height)", b.Dx(), b.Dy())
	}
}

func TestUploadPhotoOrientationMovesThePixels(t *testing.T) {
	// A 32x16 image with a red left half and a blue right half (blocks wide enough to survive the JPEG
	// chroma subsampling). Orientation 6 turns it 90 degrees clockwise: the red half ends on top.
	src := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 32; x++ {
			if x < 16 {
				src.Set(x, y, color.RGBA{R: 255, A: 255})
			} else {
				src.Set(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	e := newEnv(t)
	e.account("a1")
	data := withEXIF(t, encodeJPEG(t, src), 6)

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.jpg", "image/jpeg", data)), 200)

	img, _, _, _, _ := storedImage(t, e)
	top, _, _, _ := img.At(8, 4).RGBA()
	_, _, bottom, _ := img.At(8, 28).RGBA()
	if top < 0xC000 || bottom < 0xC000 {
		t.Fatalf("top red = %x, bottom blue = %x, want red on top and blue below", top, bottom)
	}
}

func TestUploadPhotoFitsInside512WithoutChangingTheRatio(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.jpg", "image/jpeg", encodeJPEG(t, gradient(2000, 1000)))), 200)

	img, _, _, _, _ := storedImage(t, e)
	if b := img.Bounds(); b.Dx() != 512 || b.Dy() != 256 {
		t.Fatalf("size = %dx%d, want 512x256", b.Dx(), b.Dy())
	}
}

func TestUploadPhotoDoesNotEnlargeASmallImage(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.png", "image/png", encodePNG(t, gradient(100, 50)))), 200)

	img, _, _, _, _ := storedImage(t, e)
	if b := img.Bounds(); b.Dx() != 100 || b.Dy() != 50 {
		t.Fatalf("size = %dx%d, want 100x50", b.Dx(), b.Dy())
	}
}

func TestUploadPhotoStoresAJPEGForEverySourceFormat(t *testing.T) {
	for name, c := range map[string]struct {
		declared string
		data     []byte
	}{
		"jpeg": {"image/jpeg", encodeJPEG(t, gradient(8, 8))},
		"png":  {"image/png", encodePNG(t, gradient(8, 8))},
		"webp": {"image/webp", realWebP(t)},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.account("a1")

			wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a", c.declared, c.data)), 200)

			_, format, key, contentType, _ := storedImage(t, e)
			stored, _ := photoOf(e, "a1")
			if format != "jpeg" || contentType != "image/jpeg" || key != stored || len(key) < 4 || key[len(key)-4:] != ".jpg" {
				t.Fatalf("format=%q type=%q key=%q, want a JPEG object with a .jpg key", format, contentType, key)
			}
		})
	}
}

func TestUploadPhotoPutsATransparentPNGOnAWhiteBackground(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8)) // fully transparent
	e := newEnv(t)
	e.account("a1")

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.png", "image/png", encodePNG(t, src))), 200)

	img, _, _, _, _ := storedImage(t, e)
	r, g, b, _ := img.At(4, 4).RGBA()
	if r < 0xF000 || g < 0xF000 || b < 0xF000 {
		t.Fatalf("pixel = %x %x %x, want white", r, g, b)
	}
}

func TestUploadSignatureStoresAPNGForEverySourceFormat(t *testing.T) {
	for name, c := range map[string]struct {
		declared string
		data     []byte
	}{
		"jpeg": {"image/jpeg", encodeJPEG(t, gradient(8, 8))},
		"png":  {"image/png", encodePNG(t, gradient(8, 8))},
		"webp": {"image/webp", realWebP(t)},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.account("a1")

			wantStatus(t, uploadSignature(e, e.token("a1"), filePart("ttd", c.declared, c.data)), 201)

			_, format, key, contentType, _ := storedImage(t, e)
			if format != "png" || contentType != "image/png" || len(key) < 4 || key[len(key)-4:] != ".png" {
				t.Fatalf("format=%q type=%q key=%q, want a PNG object with a .png key", format, contentType, key)
			}
		})
	}
}

func TestUploadSignatureKeepsTheAlphaOfAPNG(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	src.SetNRGBA(1, 1, color.NRGBA{R: 10, G: 20, B: 30, A: 128})
	e := newEnv(t)
	e.account("a1")

	wantStatus(t, uploadSignature(e, e.token("a1"), filePart("ttd.png", "image/png", encodePNG(t, src))), 201)

	img, _, _, _, _ := storedImage(t, e)
	_, _, _, kept := img.At(1, 1).RGBA()
	_, _, _, clear := img.At(0, 0).RGBA()
	if kept < 0x7000 || kept > 0x9000 || clear != 0 {
		t.Fatalf("alpha of the pixel = %x and of the empty pixel = %x, want about 0x8080 and 0", kept, clear)
	}
}

func TestUploadSignatureFitsInside800AndDoesNotEnlarge(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")

	wantStatus(t, uploadSignature(e, tok, filePart("ttd.png", "image/png", encodePNG(t, gradient(1600, 400)))), 201)
	img, _, _, _, _ := storedImage(t, e)
	if b := img.Bounds(); b.Dx() != 800 || b.Dy() != 200 {
		t.Fatalf("big: size = %dx%d, want 800x200", b.Dx(), b.Dy())
	}

	wantStatus(t, uploadSignature(e, tok, filePart("ttd.png", "image/png", encodePNG(t, gradient(300, 100)))), 201)
	img, _, _, _, _ = storedImage(t, e)
	if b := img.Bounds(); b.Dx() != 300 || b.Dy() != 100 {
		t.Fatalf("small: size = %dx%d, want 300x100", b.Dx(), b.Dy())
	}
}

func TestUploadSignatureDropsTheEXIFBlock(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	src := withEXIF(t, encodeJPEG(t, gradient(40, 20)), 1)

	wantStatus(t, uploadSignature(e, e.token("a1"), filePart("ttd.jpg", "image/jpeg", src)), 201)

	_, _, _, _, raw := storedImage(t, e)
	if bytes.Contains(raw, []byte("Exif")) {
		t.Fatal("the stored signature still holds EXIF")
	}
}

func TestUploadRefusesAWebPThatCannotBeDecoded(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	rec := e.upload(e.token("a1"), photoPath, filePart("a.webp", "image/webp", webpBytes()))

	wantError(t, rec, 500, "ImageProcessError", "IMAGE_PROCESS_ERROR")
	if e.store.putCount() != 0 {
		t.Fatal("an object was stored for a corrupt image")
	}
}
