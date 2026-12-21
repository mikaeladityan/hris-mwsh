package auth

import (
	"fmt"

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

// VerifyPassword reports whether plain matches the PHC hash. A hash that cannot be parsed gives an error
// and false; the caller treats it as a failed sign-in, never as a pass (BR9).
func VerifyPassword(hash, plain string) (bool, error) {
	ok, err := argon2id.ComparePasswordAndHash(plain, hash)
	if err != nil {
		return false, fmt.Errorf("auth: verify password: %w", err)
	}
	return ok, nil
}
