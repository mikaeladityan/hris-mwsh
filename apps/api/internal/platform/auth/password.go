package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/alexedwards/argon2id"
)

// params match `Bun.password.hash(plain, { algorithm: "argon2id" })` of the current API, so a hash
// made here and a hash made there are alike (m=65536, t=2, p=1).
var params = &argon2id.Params{Memory: 64 * 1024, Iterations: 2, Parallelism: 1, SaltLength: 16, KeyLength: 32}

// HashPassword returns an argon2id PHC string.
func HashPassword(plain string) (string, error) {
	hash, err := argon2id.CreateHash(plain, params)
	if err != nil {
		return "", fmt.Errorf("auth: hash password: %w", err)
	}
	return hash, nil
}

// UnusableHash returns the argon2id hash of 32 random bytes that nobody keeps. An account that waits for activation
// holds it, so no password logs in until the owner redeems a link (AA-BR1, data.md → Unusable password hash). One
// hash may serve many accounts of one run: nobody holds its preimage. It costs one argon2id hash, so callers make it
// outside every transaction and lock.
func UnusableHash() (string, error) {
	return unusableHashFrom(rand.Reader)
}

// unusableHashFrom takes the 32 bytes from source. Production passes crypto/rand; a test passes fixed bytes.
func unusableHashFrom(source io.Reader) (string, error) {
	raw := make([]byte, 32)
	if _, err := io.ReadFull(source, raw); err != nil {
		return "", fmt.Errorf("auth: random bytes: %w", err)
	}
	return HashPassword(hex.EncodeToString(raw))
}

// The length rules of a new password. They equal `new_password` in the OpenAPI spec (8 to 128 characters).
const (
	MinPasswordLength = 8
	MaxPasswordLength = 128
)

// PasswordPolicyViolations is the one policy of a new password (BR11, S03): the length and the character
// classes. It returns the message of each broken rule, length rules first, and nil when the password passes.
// The change-password route and the check of a NEW_ACCOUNT_DEFAULT_PASSWORD value that is set both call it.
func PasswordPolicyViolations(password string) []string {
	var out []string
	switch n := utf8.RuneCountInString(password); {
	case n < MinPasswordLength:
		out = append(out, fmt.Sprintf("Password harus memiliki minimal %d karakter", MinPasswordLength))
	case n > MaxPasswordLength:
		out = append(out, fmt.Sprintf("Password harus memiliki maksimal %d karakter", MaxPasswordLength))
	}
	return append(out, PasswordRuleViolations(password)...)
}

// VerifyPassword reports whether plain matches the PHC hash. A hash that cannot be parsed gives an error
// and false; the caller treats it as a failed sign-in, never as a pass (BR9).
func VerifyPassword(hash, plain string) (bool, error) {
	ok, err := argon2id.ComparePasswordAndHash(plain, hash)
	if err != nil {
		return false, fmt.Errorf("auth: verify password: %w", err)
	}
	return ok, nil
}
