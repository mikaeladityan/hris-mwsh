package accountlink_test

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
)

// AA-AC2: a token is 43 characters of URL-safe base64, and the only stored value is the SHA-256 of its 32 raw bytes.
func TestNewTokenIs43CharactersAndTheHashIsTheSHA256OfTheRawBytes(t *testing.T) {
	token, hash, err := accountlink.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 43 {
		t.Fatalf("token length = %d, want 43", len(token))
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token decodes to %d bytes (%v), want 32", len(raw), err)
	}
	want := sha256.Sum256(raw)
	if string(hash) != string(want[:]) || len(hash) != 32 {
		t.Fatalf("hash = %x, want %x", hash, want)
	}
	if again, ok := accountlink.HashToken(token); !ok || string(again) != string(hash) {
		t.Fatalf("HashToken(token) = %x, %v; want the hash of NewToken", again, ok)
	}
}

func TestNewTokenIsRandom(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		token, _, err := accountlink.NewToken()
		if err != nil {
			t.Fatal(err)
		}
		if seen[token] {
			t.Fatalf("token %q repeated", token)
		}
		seen[token] = true
	}
}

// A text that no NewToken can make gets no hash, so the redeem answers the uniform 404 with no database call.
func TestHashTokenRefusesAMalformedText(t *testing.T) {
	good, _, err := accountlink.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	for name, token := range map[string]string{
		"empty":       "",
		"too short":   good[:42],
		"too long":    good + "A",
		"padding":     good[:42] + "=",
		"bad letter":  good[:42] + "+",
		"bad slash":   good[:42] + "/",
		"space":       good[:42] + " ",
		"non-ASCII":   good[:41] + "éa",
		"trailing nl": good[:42] + "\n",
	} {
		if _, ok := accountlink.HashToken(token); ok {
			t.Errorf("%s: HashToken accepted %q", name, token)
		}
	}
}
