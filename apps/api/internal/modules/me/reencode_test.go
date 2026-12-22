package me

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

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
	// The JPEG APP1 marker bytes (0xFF 0xE1) can appear by chance in a WebP bitstream, so the chunk
	// list of the RIFF container is the check of the metadata (AC4, BR4).
	if bytes.Contains(raw, []byte("Exif")) {
		t.Fatal("the stored photo still holds EXIF")
	}
	requireOnlyImageChunks(t, raw)
}

// AC4: a 200 x 100 JPEG with GPS EXIF, XMP, an ICC profile, and orientation 6 is uploaded as a photo. The
// stored object decodes as WebP of 100 x 200 pixels, and its RIFF chunk list holds only image chunks.
func TestUploadPhotoAC4StoresAnOrientedWebPWithOnlyImageChunks(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	src := jpegWithAllMetadata(t, gradient(200, 100), 6)

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.jpg", "image/jpeg", src)), 200)

	img, format, _, _, raw := storedImage(t, e)
	if format != "webp" {
		t.Fatalf("format = %q, want webp", format)
	}
	if b := img.Bounds(); b.Dx() != 100 || b.Dy() != 200 {
		t.Fatalf("size = %dx%d, want 100x200", b.Dx(), b.Dy())
	}
	requireOnlyImageChunks(t, raw)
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

// AC1, AC9: a photo of any source format (JPEG, PNG, WebP) is stored as lossy WebP: key `.webp`, type
// `image/webp`, a `VP8 ` image chunk (lossy), and no lossless `VP8L` chunk.
func TestUploadPhotoStoresALossyWebPForEverySourceFormat(t *testing.T) {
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

			_, format, key, contentType, raw := storedImage(t, e)
			stored, _ := photoOf(e, "a1")
			if format != "webp" || contentType != "image/webp" || key != stored || !strings.HasSuffix(key, ".webp") {
				t.Fatalf("format=%q type=%q key=%q, want a WebP object with a .webp key", format, contentType, key)
			}
			if chunks := webpChunks(t, raw); !slices.Contains(chunks, "VP8 ") || slices.Contains(chunks, "VP8L") {
				t.Fatalf("chunks = %q, want the lossy chunk VP8 and no VP8L", chunks)
			}
		})
	}
}

// AC9: a larger WebP source (lossless, 40 x 20) is decoded, fitted, and stored again as lossy WebP.
func TestUploadPhotoAC9ReencodesALosslessWebPSourceAsLossyWebP(t *testing.T) {
	src, err := encodeWebPLossless(gradient(40, 20))
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	e.account("a1")

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.webp", "image/webp", src)), 200)

	img, format, _, contentType, raw := storedImage(t, e)
	if format != "webp" || contentType != "image/webp" || img.Bounds().Dx() != 40 || img.Bounds().Dy() != 20 {
		t.Fatalf("format=%q type=%q size=%v, want a 40x20 WebP", format, contentType, img.Bounds())
	}
	if chunks := webpChunks(t, raw); !slices.Contains(chunks, "VP8 ") || slices.Contains(chunks, "VP8L") {
		t.Fatalf("chunks = %q, want the lossy chunk VP8 and no VP8L", chunks)
	}
}

func TestUploadPhotoPutsATransparentPNGOnAWhiteBackground(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8)) // fully transparent
	e := newEnv(t)
	e.account("a1")

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.png", "image/png", encodePNG(t, src))), 200)

	img, _, _, _, _ := storedImage(t, e)
	// Lossy WebP stores white as video-range luma 235 (0xEB), and the pure Go decoder does not expand it
	// to 255. BR5 keeps the white background (flatten) and BR6 sets the lossy encode, so the check is
	// "near white": every channel at 0xEA or more, and the three channels close to each other. A
	// transparent pixel left black, or a gray background, still fails.
	r, g, b, _ := img.At(4, 4).RGBA()
	const nearWhite, spread = 0xEA00, 0x0300
	if r < nearWhite || g < nearWhite || b < nearWhite || max(r, g, b)-min(r, g, b) > spread {
		t.Fatalf("pixel = %x %x %x, want near white (each channel >= %x)", r, g, b, nearWhite)
	}
}

// AC3: a signature of any source format is stored as lossless WebP: key `.webp`, type `image/webp`, a
// `VP8L` image chunk, and no lossy `VP8 ` chunk.
func TestUploadSignatureStoresALosslessWebPForEverySourceFormat(t *testing.T) {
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

			_, format, key, contentType, raw := storedImage(t, e)
			if format != "webp" || contentType != "image/webp" || !strings.HasSuffix(key, ".webp") {
				t.Fatalf("format=%q type=%q key=%q, want a WebP object with a .webp key", format, contentType, key)
			}
			if chunks := webpChunks(t, raw); !slices.Contains(chunks, "VP8L") || slices.Contains(chunks, "VP8 ") {
				t.Fatalf("chunks = %q, want the lossless chunk VP8L and no VP8", chunks)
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
	requireOnlyImageChunks(t, raw)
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

// AB4: a lossless WebP file cut in half (the damage class of CVE-2023-4863 inputs) is refused by the pure
// Go decoder. The answer is 500 IMAGE_PROCESS_ERROR, nothing is stored, and the process stays up.
func TestUploadAB4RefusesATruncatedLosslessWebPWith500(t *testing.T) {
	full, err := encodeWebPLossless(gradient(64, 64))
	if err != nil {
		t.Fatal(err)
	}
	cut := full[:len(full)/2]
	e := newEnv(t)
	e.account("a1")

	photo := e.upload(e.token("a1"), photoPath, filePart("a.webp", "image/webp", cut))
	signature := uploadSignature(e, e.token("a1"), filePart("ttd.webp", "image/webp", cut))

	wantError(t, photo, 500, "ImageProcessError", "IMAGE_PROCESS_ERROR")
	wantError(t, signature, 500, "ImageProcessError", "IMAGE_PROCESS_ERROR")
	if e.store.putCount() != 0 {
		t.Fatal("an object was stored for a truncated image")
	}
}

// AB5: a source over 20 million pixels (a 6000 x 4000 gray PNG: 24 million pixels, 24 MB decoded, inside
// the decode budget) reaches the encoder only after the fit. The stored image is at most 512 pixels (photo)
// or 800 pixels (signature) on a side, so the encoder never sees the source size (C01).
func TestUploadAB5TheEncoderSeesOnlyTheFittedImage(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 6000, 4000))
	for i := range src.Pix {
		src.Pix[i] = uint8(i/6000) / 16 // horizontal bands: small after PNG compression
	}
	big := encodePNG(t, src)
	e := newEnv(t)
	e.account("a1")

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("big.png", "image/png", big)), 200)
	img, _, _, _, _ := storedImage(t, e)
	if b := img.Bounds(); b.Dx() != 512 || b.Dy() != 341 {
		t.Fatalf("photo size = %dx%d, want 512x341", b.Dx(), b.Dy())
	}

	wantStatus(t, uploadSignature(e, e.token("a1"), filePart("big.png", "image/png", big)), 201)
	img, _, _, _, _ = storedImage(t, e)
	if b := img.Bounds(); b.Dx() != 800 || b.Dy() != 533 {
		t.Fatalf("signature size = %dx%d, want 800x533", b.Dx(), b.Dy())
	}
}

// pngHeaderOnly is a PNG signature and an IHDR chunk with a real CRC, and nothing else. DecodeConfig
// reads it. A full decode of it fails. It stands for a decompression bomb without the memory of one.
func pngHeaderOnly(t testing.TB, width, height uint32, bitDepth, colorType byte) []byte {
	t.Helper()
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], width)
	binary.BigEndian.PutUint32(ihdr[4:], height)
	ihdr[8], ihdr[9] = bitDepth, colorType
	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(ihdr)))
	chunk := append([]byte("IHDR"), ihdr...)
	buf.Write(chunk)
	_ = binary.Write(&buf, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return buf.Bytes()
}

// S2-F3: the pixel count passes the 40 MP cap (36 MP) but 16-bit RGBA needs 8 bytes a pixel: 288 MB.
func TestUploadRefusesAnImageWhoseDecodedSizeIsOverTheBudgetWith422(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	bomb := pngHeaderOnly(t, 6000, 6000, 16, 6)

	photo := e.upload(e.token("a1"), photoPath, filePart("bomb.png", "image/png", bomb))
	signature := uploadSignature(e, e.token("a1"), filePart("bomb.png", "image/png", bomb))

	wantError(t, photo, 422, "ValidationError", "VALIDATION_ERROR")
	wantError(t, signature, 422, "ValidationError", "VALIDATION_ERROR")
	if e.store.putCount() != 0 {
		t.Fatalf("a refused upload reached the storage")
	}
}

func TestDecodedSizeBudget(t *testing.T) {
	cases := []struct {
		name  string
		cfg   image.Config
		allow bool
	}{
		{"8-bit RGBA 6000x6000 (144 MB)", image.Config{ColorModel: color.RGBAModel, Width: 6000, Height: 6000}, true},
		{"8-bit RGBA at the 40 MP cap (160 MB)", image.Config{ColorModel: color.NRGBAModel, Width: 8000, Height: 5000}, true},
		{"16-bit RGBA 6000x6000 (288 MB)", image.Config{ColorModel: color.RGBA64Model, Width: 6000, Height: 6000}, false},
		{"16-bit gray 6000x6000 (72 MB)", image.Config{ColorModel: color.Gray16Model, Width: 6000, Height: 6000}, true},
		{"over the pixel cap", image.Config{ColorModel: color.GrayModel, Width: 8001, Height: 5000}, false},
		{"huge sides do not overflow", image.Config{ColorModel: color.RGBA64Model, Width: 1 << 31, Height: 1 << 31}, false},
		{"no size", image.Config{ColorModel: color.RGBAModel}, false},
	}
	for _, c := range cases {
		if got := withinDecodeBudget(c.cfg); got != c.allow {
			t.Errorf("%s: withinDecodeBudget = %v, want %v", c.name, got, c.allow)
		}
	}
}

// S2-F3: two decodes run at once. A third waits and leaves when its context ends.
func TestDecodeSlotsLimitConcurrencyAndHonorTheContext(t *testing.T) {
	ctx := context.Background()
	r1, err := acquireDecodeSlot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := acquireDecodeSlot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	waiting, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if _, err := acquireDecodeSlot(waiting); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a third decode got %v, want the context error", err)
	}
	r1()
	r3, err := acquireDecodeSlot(ctx)
	if err != nil {
		t.Fatalf("no slot after a release: %v", err)
	}
	r2()
	r3()
}
