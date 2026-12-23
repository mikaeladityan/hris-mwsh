package auth

import (
	"testing"

	"github.com/alexedwards/argon2id"
)

// UseCheapPasswordHashInTests lowers the argon2id cost of HashPassword for the rest of the test binary
// (m=1024, t=1). A hash carries its own parameters, so VerifyPassword still reads both the cheap and the full
// hashes. The race detector makes the full cost about 0.6 s per hash, and a package that creates many
// accounts spends minutes on it. It panics outside a test binary, so production code can never lower the cost.
func UseCheapPasswordHashInTests() {
	if !testing.Testing() {
		panic("auth: UseCheapPasswordHashInTests called outside a test binary")
	}
	params = &argon2id.Params{Memory: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}
}
