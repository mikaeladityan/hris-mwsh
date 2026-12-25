package auth_test

import (
	"bytes"
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// PasswordPolicyViolations is the one policy of a new password (BR11): the length of the contract (8 to 128
// characters) and the four character classes. The change-password route and the start check of the default
// password call it.
func TestUnusableHashIsAnArgon2idHashNobodyCanGuess(t *testing.T) {
	a, err := auth.UnusableHash()
	if err != nil {
		t.Fatal(err)
	}
	b, err := auth.UnusableHash()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(a, "$argon2id$") {
		t.Fatalf("hash = %q, want an argon2id PHC string", a)
	}
	if a == b {
		t.Fatal("two calls gave the same hash: the random bytes are not random")
	}
	for _, guess := range []string{"", "password", "Password1!", a, strings.Repeat("0", 64)} {
		ok, err := auth.VerifyPassword(a, guess)
		if err != nil || ok {
			t.Fatalf("VerifyPassword(%q) = %v, %v; want false and no error", guess, ok, err)
		}
	}
}

// s28-F1, AA-BR1: the hash is the argon2id hash of the lower-case hex of 32 bytes from the source. A fixed source makes
// the preimage known, so the test proves the hash accepts exactly that text. The random test above cannot, because a
// guess outside its five values passes it whatever the hash holds.
func TestUnusableHashHashesTheHexOf32BytesOfTheSource(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i)
	}
	hash, err := auth.UnusableHashFrom(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("hash = %q, want an argon2id PHC string", hash)
	}
	for text, want := range map[string]bool{
		hex.EncodeToString(raw):                       true,
		strings.ToUpper(hex.EncodeToString(raw)):      false,
		string(raw):                                   false,
		hex.EncodeToString(raw[:31]):                  false,
		hex.EncodeToString(append(raw[:31:31], 0xff)): false,
	} {
		if ok, err := auth.VerifyPassword(hash, text); err != nil || ok != want {
			t.Fatalf("VerifyPassword(%q) = %v, %v; want %v", text, ok, err, want)
		}
	}

	if _, err := auth.UnusableHashFrom(bytes.NewReader(raw[:10])); err == nil {
		t.Fatal("a source with 10 bytes gave a hash, want an error")
	}
}

func TestPasswordPolicyViolations(t *testing.T) {
	const (
		tooShort = "Password harus memiliki minimal 8 karakter"
		tooLong  = "Password harus memiliki maksimal 128 karakter"
		upper    = "Password harus memiliki setidaknya satu huruf besar"
		lower    = "Password harus memiliki setidaknya satu huruf kecil"
		digit    = "Password harus memiliki setidaknya satu angka"
		special  = "Password harus memiliki setidaknya satu karakter spesial"
	)
	long := func(n int) string { return "Aa1!" + strings.Repeat("x", n-4) }
	for _, tc := range []struct {
		name, password string
		want           []string
	}{
		{"passes", "Password1!", nil},
		{"exactly 8 characters passes", "Passw0r!", nil},
		{"7 characters is too short", "Passw0!", []string{tooShort}},
		{"exactly 128 characters passes", long(128), nil},
		{"129 characters is too long", long(129), []string{tooLong}},
		{"the length counts characters, not bytes", "Pässw0r!", nil},
		{"short and without a digit", "Pass!", []string{tooShort, digit}},
		{"empty breaks every rule", "", []string{tooShort, upper, lower, digit, special}},
		{"no upper case", "password1!", []string{upper}},
		{"no lower case", "PASSWORD1!", []string{lower}},
		{"no digit", "Password!!", []string{digit}},
		{"no special", "Password11", []string{special}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := auth.PasswordPolicyViolations(tc.password); !slices.Equal(got, tc.want) {
				t.Fatalf("PasswordPolicyViolations(%q) = %q, want %q", tc.password, got, tc.want)
			}
		})
	}
}
