package employee

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"runtime"
	"strings"
	"sync"
	"unicode"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// The initial password of an imported account (BR53). 14 characters from an alphabet without look-alike letters
// (no I, l, 1, O, o, 0). The password policy needs one special character (auth.PasswordRuleViolations). The
// specials here exclude every formula start (= + - @), the CSV separators (comma, quote), and white space; the
// first character is always a letter or a digit.
const (
	importPasswordLength = 14
	passwordUpper        = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	passwordLower        = "abcdefghijkmnpqrstuvwxyz"
	passwordDigits       = "23456789"
	passwordSpecial      = "#$%&*?!~^"
	passwordFirst        = passwordUpper + passwordLower + passwordDigits
	passwordAlphabet     = passwordFirst + passwordSpecial
)

// maxHashWorkers bounds the memory of the hash phase: one argon2id hash holds 64 MiB, so at most 4 run at once.
const maxHashWorkers = 4

// generateImportPassword makes one password from crypto/rand. It holds at least one upper-case letter, one
// lower-case letter, one digit, and one special character, and passes PasswordPolicyViolations. The first
// character is a letter or a digit.
func generateImportPassword() (string, error) {
	buf := make([]byte, importPasswordLength)
	for {
		for i := range buf {
			alphabet := passwordAlphabet
			if i == 0 {
				alphabet = passwordFirst
			}
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
			if err != nil {
				return "", fmt.Errorf("employee import: random password: %w", err)
			}
			buf[i] = alphabet[n.Int64()]
		}
		if hasEveryClass(string(buf)) && len(auth.PasswordPolicyViolations(string(buf))) == 0 {
			return string(buf), nil
		}
	}
}

func hasEveryClass(p string) bool {
	var upper, lower, digit, special bool
	for _, r := range p {
		upper, lower, digit = upper || unicode.IsUpper(r), lower || unicode.IsLower(r), digit || unicode.IsDigit(r)
		special = special || strings.ContainsRune(passwordSpecial, r)
	}
	return upper && lower && digit && special
}

// hashImportPasswords hashes each value with argon2id in a bounded pool and keeps the order. It runs before the
// publish transaction begins, so the hash time is outside every lock (BR53 item 2).
func hashImportPasswords(ctx context.Context, plain []string) ([]string, error) {
	out := make([]string, len(plain))
	slots := make(chan struct{}, min(runtime.NumCPU(), maxHashWorkers))
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)
	for i, p := range plain {
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-slots; wg.Done() }()
			hash, err := auth.HashPassword(p)
			if err == nil {
				err = ctx.Err()
			}
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			out[i] = hash
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// unusableHash is the hash of random bytes that nobody holds: the account of a resign row cannot log in (BR53 item 3).
func unusableHash(ctx context.Context) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("employee import: random bytes: %w", err)
	}
	hashes, err := hashImportPasswords(ctx, []string{fmt.Sprintf("%x", raw)})
	if err != nil {
		return "", err
	}
	return hashes[0], nil
}
