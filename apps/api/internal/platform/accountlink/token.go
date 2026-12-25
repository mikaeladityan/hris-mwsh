package accountlink

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

const (
	// tokenBytes is the entropy of a token: 256 bits (AA-BR2).
	tokenBytes = 32
	// TokenLength is the length of the token text: 32 bytes in URL-safe base64 with no padding.
	TokenLength = 43
)

// NewToken makes a token and its hash. The token is shown once and never stored; the table keeps only the hash.
// SHA-256 is enough: the input has 256 bits of entropy, so a slow hash adds cost and no safety (data.md → Token).
func NewToken() (token string, hash []byte, err error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("accountlink: random bytes: %w", err)
	}
	sum := sha256.Sum256(raw)
	return base64.RawURLEncoding.EncodeToString(raw), sum[:], nil
}

// HashToken returns the SHA-256 of the raw bytes of a token text. It reports false for any text that no NewToken
// can make (wrong length, a character outside the alphabet, padding), so the caller answers the uniform 404 and
// makes no database call.
func HashToken(token string) ([]byte, bool) {
	if len(token) != TokenLength {
		return nil, false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != tokenBytes {
		return nil, false
	}
	sum := sha256.Sum256(raw)
	return sum[:], true
}
