package devicesession

import (
	"strings"
	"testing"
	"time"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// Retro s13-F1: `accessTokenExpiresIn` is the time left on the clock of the service. `iat` comes from the Postgres clock
// and can differ from Now. The BFF counts the answer from the moment it arrives, so a value counted from `iat` makes it
// keep an expired token.
func TestIssueAccessExpiresInCountsFromNow(t *testing.T) {
	tokens, err := platformauth.NewTokens(strings.Repeat("ab", 32), 15*time.Minute, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	issuer := Issuer{Tokens: tokens, AccessTTL: 15 * time.Minute}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

	session, err := issuer.Issue(AccountRow{}, "jti", "fam", Times{
		Now:              now,
		IssuedAt:         now.Add(-time.Minute), // the Postgres clock runs one minute behind the service
		RefreshExpiresAt: now.Add(7 * 24 * time.Hour),
		AbsoluteEnd:      now.Add(90 * 24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}

	// The token ends at 12:14 (iat 11:59 + 15 min): 14 minutes from Now.
	if want := 14 * 60; session.AccessTokenExpiresIn != want {
		t.Fatalf("accessTokenExpiresIn = %d, want %d", session.AccessTokenExpiresIn, want)
	}
}

func TestIssueAccessExpiresInStopsAtTheAbsoluteEnd(t *testing.T) {
	tokens, err := platformauth.NewTokens(strings.Repeat("ab", 32), 15*time.Minute, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	issuer := Issuer{Tokens: tokens, AccessTTL: 15 * time.Minute}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

	session, err := issuer.Issue(AccountRow{}, "jti", "fam", Times{
		Now: now, IssuedAt: now, RefreshExpiresAt: now.Add(10 * time.Minute), AbsoluteEnd: now.Add(10 * time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := 10 * 60; session.AccessTokenExpiresIn != want {
		t.Fatalf("accessTokenExpiresIn = %d, want %d (the absolute end)", session.AccessTokenExpiresIn, want)
	}
}
