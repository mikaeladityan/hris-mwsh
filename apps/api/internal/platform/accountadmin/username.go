package accountadmin

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin/store"
)

// The username rules of employee BR58. This file is the one place of the rule: the live create and the Go
// migration 00014 both call UsernameBase and AllocateUsername.
const (
	usernameMinLength = 3
	usernameMaxLength = 30
	// usernameMaxNumber is the largest suffix: past it the create answers 409 USERNAME_ALLOCATION_FAILED.
	usernameMaxNumber = 9999
	// usernameMaxLostRaces is the number of lost races (not of candidates) that one allocation accepts.
	usernameMaxLostRaces = 10
	// usernameFallback is the base of a name with no letter at all.
	usernameFallback = "user"
	// usernamePrefixLength is the longest base prefix that every candidate of the base shares: the longest suffix
	// has 4 digits, so a base over 26 characters is cut by the suffix and only 26 characters stay common.
	usernamePrefixLength = usernameMaxLength - len("9999")
)

// usernameShape is the database CHECK of a username (00013): the base and every candidate hold only [a-z0-9].
var usernameShape = regexp.MustCompile(`^[a-z][a-z0-9]{2,29}$`)

// ErrUsernameShape means that UsernameBase made a value outside the shape. It is a code defect, never user input:
// the create answers 500 and writes nothing (AC132).
var ErrUsernameShape = errors.New("accountadmin: the generated username base has a wrong shape")

// ErrUsernameAllocationFailed means that no username was written: 10 races were lost, or no number from 2 to 9999
// is free. The create maps it to 409 USERNAME_ALLOCATION_FAILED; the migration leaves the account without a row.
var ErrUsernameAllocationFailed = errors.New("accountadmin: no username could be allocated")

// UsernameBase makes the base of the username from a full name (BR58 items 2 and 3). Only white space splits the
// name into words. Inside a word, accents fold to ASCII, the letters go to lower case, and every character that is
// not a to z goes. A word with no letter left is skipped. The base is the whole first word plus the first letter of
// each later word, cut at 30, padded with 0 to 3, or "user" for a name with no letter.
func UsernameBase(fullName string) (string, error) {
	var words []string
	for _, field := range strings.Fields(fullName) {
		if word := lettersOnly(field); word != "" {
			words = append(words, word)
		}
	}
	base := usernameFallback
	if len(words) > 0 {
		var b strings.Builder
		b.WriteString(words[0])
		for _, word := range words[1:] {
			b.WriteByte(word[0])
		}
		base = b.String()
	}
	if len(base) > usernameMaxLength {
		base = base[:usernameMaxLength]
	}
	for len(base) < usernameMinLength {
		base += "0"
	}
	if !usernameShape.MatchString(base) {
		return "", ErrUsernameShape
	}
	return base, nil
}

// lettersOnly folds accents and keeps the letters a to z in lower case.
func lettersOnly(word string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(word) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		r = unicode.ToLower(r)
		if r >= 'a' && r <= 'z' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// UsernameStore is the small interface of the allocator. The live adapter wraps the sqlc queries on a DBTX. The
// migration uses the same adapter on its own connection, so the rule exists once. A test passes a fake that forces
// a lost race.
type UsernameStore interface {
	// TakenIdentifiers returns every identifier of every kind that starts with prefix and matches the anchored regex shape.
	TakenIdentifiers(ctx context.Context, prefix, shape string) ([]string, error)
	// InsertUsername writes one USERNAME row. It returns false when the name was taken in the meantime.
	InsertUsername(ctx context.Context, username, accountID string) (bool, error)
}

type queriesUsernameStore struct{ q *store.Queries }

// NewUsernameStore returns the live adapter on a pool or a transaction.
func NewUsernameStore(d DBTX) UsernameStore { return queriesUsernameStore{q: store.New(d)} }

func (s queriesUsernameStore) TakenIdentifiers(ctx context.Context, prefix, shape string) ([]string, error) {
	return s.q.ListTakenIdentifiers(ctx, store.ListTakenIdentifiersParams{Prefix: prefix, Shape: shape})
}

func (s queriesUsernameStore) InsertUsername(ctx context.Context, username, accountID string) (bool, error) {
	n, err := s.q.InsertUsernameIdentifier(ctx, store.InsertUsernameIdentifierParams{Identifier: username, AccountID: accountID})
	return n == 1, err
}

// usernameCandidate is the name for number n: n = 1 is the base, a later number is appended and the base is cut so
// that the result stays at 30 characters or less.
func usernameCandidate(base string, n int) string {
	if n == 1 {
		return base
	}
	suffix := strconv.Itoa(n)
	stem := base
	if len(stem)+len(suffix) > usernameMaxLength {
		stem = stem[:usernameMaxLength-len(suffix)]
	}
	return stem + suffix
}

// AllocateUsername writes the first free username of a base for the account and returns it (BR58 items 4 and 7).
// One query reads every taken name of the base, of every identifier kind. The smallest free number from 1 (the base
// itself) to 9999 wins. The insert has ON CONFLICT DO NOTHING; 0 rows means a concurrent writer won, and the loop
// reads again, so each retry starts after the number just taken. After the 10th lost race it returns
// ErrUsernameAllocationFailed, as it does when no number is free.
func AllocateUsername(ctx context.Context, s UsernameStore, accountID, base string) (string, error) {
	if !usernameShape.MatchString(base) {
		return "", ErrUsernameShape
	}
	prefix, shape := base, "^"+base+"[0-9]*$"
	if len(base) > usernamePrefixLength {
		prefix = base[:usernamePrefixLength]
		shape = "^" + prefix + "[a-z0-9]*$"
	}
	for lost := 0; lost < usernameMaxLostRaces; {
		taken, err := s.TakenIdentifiers(ctx, prefix, shape)
		if err != nil {
			return "", fmt.Errorf("accountadmin: read taken identifiers: %w", err)
		}
		set := make(map[string]struct{}, len(taken))
		for _, name := range taken {
			set[name] = struct{}{}
		}
		candidate := ""
		for n := 1; n <= usernameMaxNumber; n++ {
			if c := usernameCandidate(base, n); !contains(set, c) {
				candidate = c
				break
			}
		}
		if candidate == "" {
			return "", ErrUsernameAllocationFailed
		}
		inserted, err := s.InsertUsername(ctx, candidate, accountID)
		if err != nil {
			return "", fmt.Errorf("accountadmin: insert username: %w", err)
		}
		if inserted {
			return candidate, nil
		}
		lost++
	}
	return "", ErrUsernameAllocationFailed
}

func contains(set map[string]struct{}, name string) bool {
	_, ok := set[name]
	return ok
}
