package accountadmin

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin/store"
)

// The username rules of employee BR58. This file is the one place of the rule: the live create and the Go
// migration 00036 both call UsernameCandidates and AllocateUsername. A username is exactly 3 lowercase letters.
const (
	usernameLength = 3
	// usernameMaxLostRaces is the number of lost races (not of candidates) that one allocation accepts.
	usernameMaxLostRaces = 10
)

// usernameShape is the database CHECK of a username (00035): exactly 3 letters a to z.
var usernameShape = regexp.MustCompile(`^[a-z]{3}$`)

// ErrUsernameShape means that a candidate is outside the shape. It is a code defect, never user input.
var ErrUsernameShape = errors.New("accountadmin: a username candidate has a wrong shape")

// ErrUsernameExhausted means that every candidate of the name is taken, or that the name has fewer than 3 letters.
// The account gets no USERNAME row; HR or the employee sets one by hand (BR58 item 6).
var ErrUsernameExhausted = errors.New("accountadmin: every username candidate of the name is taken")

// ErrUsernameAllocationFailed means that 10 races were lost. The create maps it to 409 USERNAME_ALLOCATION_FAILED;
// the same request later succeeds.
var ErrUsernameAllocationFailed = errors.New("accountadmin: no username could be allocated")

// UsernameCandidates returns the usernames of a full name in the order that the allocator tries them (BR58 items 2
// and 3). Only white space splits the name into words. Inside a word, accents fold to ASCII, the letters go to lower
// case, and every character that is not a to z goes. A word with no letter left is skipped. A name of fewer than 3
// letters has no candidate.
//
// The first candidate (the base) holds the initials of the first three words. A name of fewer than 3 words fills
// the gap with the smallest unused letter positions, so the first word gives its next letters first, then the
// next word. The base keeps the left-to-right order of the letters: Mikael Aditya N is man, Ragel Listyino is ral,
// and Kujang is kuj.
//
// The other candidates are every three-letter subsequence of the name letters with the first letter fixed at the
// first letter of the first word, left to right. Three groups, in this order: the second letter is a word initial;
// the second is not and the third is; neither is. Inside a group the position of the second letter ascends, then
// the position of the third. A string that two position sets give is listed once. The list is the same for the
// same name.
func UsernameCandidates(fullName string) []string {
	var letters []byte
	var isInitial []bool
	var wordStarts []int
	for _, field := range strings.Fields(fullName) {
		word := lettersOnly(field)
		if word == "" {
			continue
		}
		wordStarts = append(wordStarts, len(letters))
		for i := 0; i < len(word); i++ {
			letters = append(letters, word[i])
			isInitial = append(isInitial, i == 0)
		}
	}
	n := len(letters)
	if n < usernameLength {
		return nil
	}

	// The base positions: the initials of the first three words, then the smallest unused positions.
	chosen := map[int]bool{}
	for i := 0; i < len(wordStarts) && i < usernameLength; i++ {
		chosen[wordStarts[i]] = true
	}
	for pos := 0; len(chosen) < usernameLength; pos++ {
		chosen[pos] = true
	}
	basePositions := make([]int, 0, usernameLength)
	for pos := range chosen {
		basePositions = append(basePositions, pos)
	}
	sort.Ints(basePositions)
	text := func(a, b, c int) string { return string([]byte{letters[a], letters[b], letters[c]}) }
	base := text(basePositions[0], basePositions[1], basePositions[2])

	type triple struct{ second, third, group int }
	var others []triple
	for second := 1; second < n-1; second++ {
		for third := second + 1; third < n; third++ {
			group := 2
			switch {
			case isInitial[second]:
				group = 0
			case isInitial[third]:
				group = 1
			}
			others = append(others, triple{second, third, group})
		}
	}
	sort.SliceStable(others, func(i, j int) bool {
		a, b := others[i], others[j]
		if a.group != b.group {
			return a.group < b.group
		}
		if a.second != b.second {
			return a.second < b.second
		}
		return a.third < b.third
	})

	out := []string{base}
	seen := map[string]bool{base: true}
	for _, t := range others {
		c := text(0, t.second, t.third)
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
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
	// TakenIdentifiers returns the identifiers of every kind that equal one of the candidates (a primary key lookup).
	TakenIdentifiers(ctx context.Context, candidates []string) ([]string, error)
	// InsertUsername writes one USERNAME row. It returns false when the name was taken in the meantime.
	InsertUsername(ctx context.Context, username, accountID string) (bool, error)
}

type queriesUsernameStore struct{ q *store.Queries }

// NewUsernameStore returns the live adapter on a pool or a transaction.
func NewUsernameStore(d DBTX) UsernameStore { return queriesUsernameStore{q: store.New(d)} }

func (s queriesUsernameStore) TakenIdentifiers(ctx context.Context, candidates []string) ([]string, error) {
	return s.q.ListTakenIdentifiers(ctx, candidates)
}

func (s queriesUsernameStore) InsertUsername(ctx context.Context, username, accountID string) (bool, error) {
	n, err := s.q.InsertUsernameIdentifier(ctx, store.InsertUsernameIdentifierParams{Identifier: username, AccountID: accountID})
	return n == 1, err
}

// AllocateUsername writes the first free candidate for the account and returns it (BR58 items 3 and 7). One query
// reads which candidates are taken, of every identifier kind. The first free one wins. The insert has ON CONFLICT
// DO NOTHING; 0 rows means a concurrent writer won, and the loop reads again, so the retry takes the next free
// candidate. When no candidate is free it returns ErrUsernameExhausted and writes nothing. After the 10th lost
// race it returns ErrUsernameAllocationFailed.
func AllocateUsername(ctx context.Context, s UsernameStore, accountID string, candidates []string) (string, error) {
	for _, c := range candidates {
		if !usernameShape.MatchString(c) {
			return "", ErrUsernameShape
		}
	}
	if len(candidates) == 0 {
		return "", ErrUsernameExhausted
	}
	for lost := 0; lost < usernameMaxLostRaces; {
		taken, err := s.TakenIdentifiers(ctx, candidates)
		if err != nil {
			return "", fmt.Errorf("accountadmin: read taken identifiers: %w", err)
		}
		set := make(map[string]struct{}, len(taken))
		for _, name := range taken {
			set[name] = struct{}{}
		}
		candidate := ""
		for _, c := range candidates {
			if _, isTaken := set[c]; !isTaken {
				candidate = c
				break
			}
		}
		if candidate == "" {
			return "", ErrUsernameExhausted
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
