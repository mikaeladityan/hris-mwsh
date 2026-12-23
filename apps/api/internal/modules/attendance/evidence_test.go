package attendance_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	stdjpeg "image/jpeg"
	"image/png"
	"net/http"
	"testing"
)

// exifBlock is an APP1 segment with a fake EXIF GPS block and a device name, as a phone camera writes it.
func exifBlock() []byte {
	body := []byte("Exif\x00\x00MM\x00*GPSLatitude=-6.2000 GPSLongitude=106.8166 Make=TestPhone Model=Pixel-X")
	seg := []byte{0xff, 0xe1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(body)+2))
	return append(seg, body...)
}

func gradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 4), G: uint8(y * 4), B: 90, A: 255})
		}
	}
	return img
}

// jpegWithEXIF is a real JPEG with the EXIF block right after the SOI marker.
func jpegWithEXIF(t testing.TB) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := stdjpeg.Encode(&buf, gradient(40, 30), nil); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	out := append([]byte{}, raw[:2]...)
	out = append(out, exifBlock()...)
	return append(out, raw[2:]...)
}

// metadataSegments lists the marker bytes of the segments before the scan that can carry metadata: APP1 to APP15 and
// COM. APP0 (JFIF) holds no personal data.
func metadataSegments(t testing.TB, data []byte) []byte {
	t.Helper()
	var found []byte
	pos := 2 // after SOI
	for pos+4 <= len(data) && data[pos] == 0xff {
		marker := data[pos+1]
		if marker == 0xda { // SOS: the pixels follow
			return found
		}
		if (marker >= 0xe1 && marker <= 0xef) || marker == 0xfe {
			found = append(found, marker)
		}
		pos += 2 + int(binary.BigEndian.Uint16(data[pos+2:]))
	}
	return found
}

// storedSelfie is the only object that a punch stored.
func (e *env) storedSelfie() []byte {
	e.t.Helper()
	e.storage.mu.Lock()
	defer e.storage.mu.Unlock()
	if len(e.storage.objects) != 1 {
		e.t.Fatalf("objects = %d, want 1", len(e.storage.objects))
	}
	for _, v := range e.storage.objects {
		return v
	}
	return nil
}

// T12b: a JPEG with an EXIF GPS block goes in; the stored object holds the pixels only.
func TestTheStoredSelfieHasNoEXIFMetadata(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	o := withNote(e.newPunch(w))
	o.photo = jpegWithEXIF(t)
	if len(metadataSegments(t, o.photo)) == 0 {
		t.Fatal("the test image must carry an EXIF segment")
	}
	e.mustIn(o)
	stored := e.storedSelfie()
	if got := metadataSegments(t, stored); len(got) != 0 {
		t.Fatalf("stored selfie keeps metadata segments %x", got)
	}
	for _, secret := range []string{"Exif", "GPSLatitude", "GPSLongitude", "TestPhone", "Pixel-X"} {
		if bytes.Contains(stored, []byte(secret)) {
			t.Fatalf("stored selfie still holds %q", secret)
		}
	}
	img, err := stdjpeg.Decode(bytes.NewReader(stored))
	if err != nil {
		t.Fatalf("stored selfie is not a JPEG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 40 || b.Dy() != 30 {
		t.Fatalf("stored size = %dx%d, want 40x30", b.Dx(), b.Dy())
	}
}

// T12b: a PNG goes in with a text chunk; the stored object is a JPEG with the pixels only.
func TestAPNGSelfieIsStoredAsPixelsOnly(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	var buf bytes.Buffer
	if err := png.Encode(&buf, gradient(20, 20)); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	// A tEXt chunk after IHDR (8 byte signature + 25 byte IHDR chunk), with a valid CRC: the decoder checks it.
	text := []byte("Comment\x00GPS -6.2 106.8")
	chunk := make([]byte, 4, 12+len(text))
	binary.BigEndian.PutUint32(chunk, uint32(len(text)))
	chunk = append(chunk, []byte("tEXt")...)
	chunk = append(chunk, text...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	withText := append(append(append([]byte{}, raw[:33]...), chunk...), raw[33:]...)
	o := withNote(e.newPunch(w))
	o.photo = withText
	e.mustIn(o)
	stored := e.storedSelfie()
	if bytes.Contains(stored, []byte("GPS -6.2")) || bytes.Contains(stored, []byte("tEXt")) {
		t.Fatal("stored selfie still holds the PNG text chunk")
	}
	if _, err := stdjpeg.Decode(bytes.NewReader(stored)); err != nil {
		t.Fatalf("stored selfie is not a JPEG: %v", err)
	}
}

// T12b: the checksum (BR37) is of the stored pixels, so the same photo with other metadata gives the same checksum.
func TestTheChecksumIgnoresMetadata(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	o := withNote(e.newPunch(w))
	o.photo = jpegWithEXIF(t)
	res := e.mustIn(o)
	var plain bytes.Buffer
	if err := stdjpeg.Encode(&plain, gradient(40, 30), nil); err != nil {
		t.Fatal(err)
	}
	other := e.worker()
	p2 := withNote(e.newPunch(other))
	p2.photo = plain.Bytes()
	res2 := e.mustIn(p2)
	a := queryString(t, e.pool, `SELECT encode(photo_sha256, 'hex') FROM attendance_punches WHERE id = $1`, res.PunchID)
	b := queryString(t, e.pool, `SELECT encode(photo_sha256, 'hex') FROM attendance_punches WHERE id = $1`, res2.PunchID)
	if a != b {
		t.Fatalf("checksums differ: %s and %s", a, b)
	}
}

// T12b: a body with the JPEG magic bytes that does not decode is refused, and nothing is stored.
func TestAnUndecodableImageIsRefused(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	o := withNote(e.newPunch(w))
	o.photo = append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{0x42}, 500)...)
	rec := e.clockIn(o)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "")
	if e.storage.count() != 0 || e.punchCount() != 0 {
		t.Fatal("a refused image must store nothing")
	}
}

// T12b: a small file that declares a huge image is refused before the decode allocates the pixels.
func TestAHugeDeclaredImageIsRefused(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	var buf bytes.Buffer
	if err := stdjpeg.Encode(&buf, gradient(16, 16), nil); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	sof := bytes.Index(raw, []byte{0xff, 0xc0})
	if sof < 0 {
		t.Fatal("no SOF0 marker")
	}
	binary.BigEndian.PutUint16(raw[sof+5:], 30000) // height
	binary.BigEndian.PutUint16(raw[sof+7:], 30000) // width
	o := withNote(e.newPunch(w))
	o.photo = raw
	rec := e.clockIn(o)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "")
	if e.storage.count() != 0 {
		t.Fatal("a refused image must store nothing")
	}
}
