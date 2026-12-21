package me

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// pngBytes is a real PNG of 1x1 pixel.
func pngBytes(t testing.TB) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// jpegBytes is a real JPEG of 2x2 pixels.
func jpegBytes(t testing.TB) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// webpBytes has the RIFF header of a WebP file. The module reads the first bytes only.
func webpBytes() []byte {
	return append([]byte("RIFF\x1a\x00\x00\x00WEBPVP8 "), make([]byte, 16)...)
}

// sized pads data with zero bytes up to size bytes, so the signature at the start stays valid.
func sized(data []byte, size int) []byte {
	if len(data) >= size {
		return data[:size]
	}
	return append(append([]byte(nil), data...), make([]byte, size-len(data))...)
}

func TestCheckImageAcceptsRealJPEGPNGAndWebP(t *testing.T) {
	for _, c := range []struct {
		name, declared string
		data           []byte
	}{
		{"png", "image/png", pngBytes(t)},
		{"jpeg", "image/jpeg", jpegBytes(t)},
		{"webp", "image/webp", webpBytes()},
	} {
		got, err := checkImage(c.declared, c.data)
		if err != nil || got != c.declared {
			t.Errorf("%s: got %q, %v; want %q", c.name, got, err, c.declared)
		}
	}
}

func TestCheckImageRefusesADeclaredTypeOutsideTheList(t *testing.T) {
	for _, declared := range []string{"image/gif", "application/pdf", "", "application/octet-stream", "text/plain"} {
		if _, err := checkImage(declared, pngBytes(t)); err == nil {
			t.Errorf("declared %q was accepted", declared)
		}
	}
}

func TestCheckImageReadsTheRealTypeFromTheFirstBytes(t *testing.T) {
	cases := []struct {
		name, declared string
		data           []byte
	}{
		{"text declared as jpeg", "image/jpeg", []byte("fake-img")},
		{"GIF content declared as png", "image/png", []byte("GIF89a\x01\x00\x01\x00")},
		{"PNG content declared as jpeg", "image/jpeg", pngBytes(t)},
		{"JPEG content declared as webp", "image/webp", jpegBytes(t)},
		{"empty file", "image/png", nil},
		{"png signature with a broken header", "image/png", []byte("\x89PNG\r\n\x1a\ngarbage")},
		{"jpeg signature with a broken header", "image/jpeg", []byte("\xff\xd8\xff\x00garbage")},
	}
	for _, c := range cases {
		if _, err := checkImage(c.declared, c.data); err == nil {
			t.Errorf("%s was accepted", c.name)
		}
	}
}
