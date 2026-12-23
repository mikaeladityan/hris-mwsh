package attendance

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"regexp"

	"golang.org/x/image/webp"
)

// selfie is a checked photo: the bytes, the type that the magic bytes show, and the SHA-256 checksum (BR37).
type selfie struct {
	data        []byte
	contentType string
	ext         string
	sum         [sha256.Size]byte
}

var (
	magicJPEG = []byte{0xff, 0xd8, 0xff}
	magicPNG  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	magicRIFF = []byte("RIFF")
	magicWEBP = []byte("WEBP")
)

func errSelfieType() error {
	return errValidation("photo_type", "Foto harus berupa gambar JPEG, PNG, atau WebP dari kamera", "photo")
}

// checkSelfie reads the type from the first bytes, never from the declared type or the file name (S07, AB6). It then
// decodes the image and encodes the pixels again as a JPEG, so no EXIF block, GPS point, device name, or text chunk of
// the upload reaches the object (T12b). The checksum (BR37) is of the stored bytes. The stored object is a private
// object, never served to a browser as HTML.
func checkSelfie(data []byte) (selfie, error) {
	var decode func(io.Reader) (image.Image, error)
	var config func(io.Reader) (image.Config, error)
	switch {
	case bytes.HasPrefix(data, magicJPEG):
		decode, config = jpeg.Decode, jpeg.DecodeConfig
	case bytes.HasPrefix(data, magicPNG):
		decode, config = png.Decode, png.DecodeConfig
	case len(data) >= 12 && bytes.Equal(data[:4], magicRIFF) && bytes.Equal(data[8:12], magicWEBP):
		decode, config = webp.Decode, webp.DecodeConfig
	default:
		return selfie{}, errSelfieType()
	}
	cfg, err := config(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > selfieMaxPixels/cfg.Height {
		return selfie{}, errSelfieType()
	}
	img, err := decode(bytes.NewReader(data))
	if err != nil {
		return selfie{}, errSelfieType()
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: selfieJPEGQuality}); err != nil {
		return selfie{}, fmt.Errorf("attendance: encode the selfie: %w", err)
	}
	return selfie{data: out.Bytes(), contentType: "image/jpeg", ext: "jpg", sum: sha256.Sum256(out.Bytes())}, nil
}

// newSelfieKey is a random object key with no employee id and no name (BR47).
func newSelfieKey(ext string) (string, error) {
	raw := make([]byte, selfieKeyRandomBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("attendance: random selfie key: %w", err)
	}
	return "attendance/selfies/" + hex.EncodeToString(raw) + "." + ext, nil
}

// mobileAgent matches the user agents of a phone or a tablet (BR39). Anything else sets NON_MOBILE_AGENT.
var mobileAgent = regexp.MustCompile(`(?i)mobi|android|iphone|ipad|ipod`)

func isMobileAgent(userAgent string) bool { return mobileAgent.MatchString(userAgent) }

// deviceHash is the SHA-256 of the random device id of the browser. The store holds the hash only (BR38).
func deviceHash(deviceID string) []byte {
	sum := sha256.Sum256([]byte(deviceID))
	return sum[:]
}
