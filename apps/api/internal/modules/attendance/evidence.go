package attendance

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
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

// checkSelfie reads the type from the first bytes, never from the declared type or the file name (S07, AB6). The file is
// stored as it came; the type is a private object, never served to a browser as HTML.
func checkSelfie(data []byte) (selfie, error) {
	s := selfie{data: data, sum: sha256.Sum256(data)}
	switch {
	case bytes.HasPrefix(data, magicJPEG):
		s.contentType, s.ext = "image/jpeg", "jpg"
	case bytes.HasPrefix(data, magicPNG):
		s.contentType, s.ext = "image/png", "png"
	case len(data) >= 12 && bytes.Equal(data[:4], magicRIFF) && bytes.Equal(data[8:12], magicWEBP):
		s.contentType, s.ext = "image/webp", "webp"
	default:
		return selfie{}, errValidation("photo_type", "Foto harus berupa gambar JPEG, PNG, atau WebP dari kamera", "photo")
	}
	return s, nil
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
