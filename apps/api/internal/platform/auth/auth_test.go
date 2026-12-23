package auth

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"aidanwoods.dev/go-paseto"
)

// current is the fixture that the TypeScript API wrote (testdata/current-api.json).
type current struct {
	Key          string `json:"key"`
	Access       string `json:"access"`
	ActAs        string `json:"actAs"`
	ExpiredActAs string `json:"expiredActAs"`
	ExpiredAcc   string `json:"expiredAccess"`
	Refresh      string `json:"refresh"`
	Password     string `json:"password"`
	Hash         string `json:"hash"`
}

func loadCurrent(t *testing.T) current {
	t.Helper()
	raw, err := os.ReadFile("testdata/current-api.json")
	if err != nil {
		t.Fatal(err)
	}
	var c current
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func newTokens(t *testing.T, key string) *Tokens {
	t.Helper()
	tk, err := NewTokens(key, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func TestNewTokensRejectsBadKey(t *testing.T) {
	for _, key := range []string{"", "abc", strings.Repeat("z", 64), strings.Repeat("a", 62)} {
		if _, err := NewTokens(key, time.Minute, time.Hour); err == nil {
			t.Errorf("key %q was accepted", key)
		}
	}
}

// ADR 0031 §7: a v3.local token from the current API decrypts.
func TestAccessTokenFromCurrentAPIDecrypts(t *testing.T) {
	c := loadCurrent(t)
	got, err := newTokens(t, c.Key).DecryptAccess(c.Access)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got.Sub != "acc-1" || got.Role != "admin-hr" || got.Email != "a@example.test" || got.Fid != "fam1" || got.IsSystem {
		t.Fatalf("claims = %+v", got)
	}
	if strings.Join(got.Perms, ",") != "user:read,user:create" {
		t.Fatalf("perms = %v", got.Perms)
	}
	if got.Act != nil {
		t.Fatalf("act = %+v, want nil", got.Act)
	}
	want := time.Date(2026, 12, 1, 0, 0, 0, 123_000_000, time.UTC)
	if got.IssuedAt == nil || !got.IssuedAt.Equal(want) {
		t.Fatalf("iat = %v, want %v (millisecond precision)", got.IssuedAt, want)
	}
}

func TestActAsTokenFromCurrentAPIDecrypts(t *testing.T) {
	c := loadCurrent(t)
	got, err := newTokens(t, c.Key).DecryptAccess(c.ActAs)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got.Sub != "target-1" || got.Act == nil || got.Act.Sub != "acc-1" || got.Act.SID != "sid1" || got.Act.Email != "a@example.test" {
		t.Fatalf("claims = %+v act=%+v", got, got.Act)
	}
}

func TestRefreshTokenFromCurrentAPIDecrypts(t *testing.T) {
	c := loadCurrent(t)
	got, err := newTokens(t, c.Key).DecryptRefresh(c.Refresh)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got.Sub != "acc-1" || got.FID != "fam1" || got.JTI != strings.Repeat("j", 64) {
		t.Fatalf("claims = %+v", got)
	}
}

func TestDecryptRefusesBadTokens(t *testing.T) {
	c := loadCurrent(t)
	tk := newTokens(t, c.Key)
	if _, err := tk.DecryptAccess(c.ExpiredAcc); err == nil {
		t.Error("an expired access token decrypted")
	}
	if _, err := tk.DecryptAccess(c.Refresh); err == nil {
		t.Error("a refresh token passed as an access token")
	}
	if _, err := tk.DecryptRefresh(c.Access); err == nil {
		t.Error("an access token passed as a refresh token")
	}
	if _, err := tk.DecryptAccess("not-a-token"); err == nil {
		t.Error("garbage decrypted")
	}
	other := newTokens(t, strings.Repeat("ab", 32))
	if _, err := other.DecryptAccess(c.Access); err == nil {
		t.Error("a token decrypted with another key")
	}
}

// BR9 of the act-as plan: only an expired act-as access token may be read past its exp.
func TestDecryptExpiredActAs(t *testing.T) {
	c := loadCurrent(t)
	tk := newTokens(t, c.Key)
	got, err := tk.DecryptExpiredActAs(c.ExpiredActAs)
	if err != nil || got.Act == nil || got.Act.SID != "sid1" {
		t.Fatalf("expired act-as: %+v, %v", got, err)
	}
	for name, tok := range map[string]string{
		"live act-as":         c.ActAs,
		"expired, not act-as": c.ExpiredAcc,
		"refresh":             c.Refresh,
	} {
		if _, err := tk.DecryptExpiredActAs(tok); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestEncryptAccessRoundTripKeepsMilliseconds(t *testing.T) {
	c := loadCurrent(t)
	tk := newTokens(t, c.Key)
	issued := time.Now().UTC().Add(-time.Minute).Truncate(time.Millisecond)
	tok, err := tk.EncryptAccess(AccessClaims{Sub: "a", Role: "r", Perms: []string{"x"}, Email: "e@x", Fid: "f"}, IssueOptions{IssuedAt: issued, ExpiresAt: issued.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := tk.DecryptAccess(tok)
	if err != nil {
		t.Fatal(err)
	}
	if got.IssuedAt == nil || !got.IssuedAt.Equal(issued) {
		t.Fatalf("iat = %v, want %v", got.IssuedAt, issued)
	}
	// The wire form is the ISO form of the TypeScript API, so its own parser reads it back.
	key, _ := paseto.V3SymmetricKeyFromHex(c.Key)
	raw, err := paseto.NewParserWithoutExpiryCheck().ParseV3Local(key, tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	iat, _ := raw.GetString("iat")
	if !regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$`).MatchString(iat) {
		t.Fatalf("iat wire form = %q", iat)
	}
	if typ, _ := raw.GetString("type"); typ != "access" {
		t.Fatalf("type = %q", typ)
	}
}

func TestEncryptAccessDefaultsToTheTTL(t *testing.T) {
	c := loadCurrent(t)
	tk := newTokens(t, c.Key)
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	tk.now = func() time.Time { return now }
	tok, err := tk.EncryptAccess(AccessClaims{Sub: "a"}, IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	key, _ := paseto.V3SymmetricKeyFromHex(c.Key)
	raw, err := paseto.NewParserWithoutExpiryCheck().ParseV3Local(key, tok, nil)
	if err != nil {
		t.Fatal(err)
	}
	if exp, _ := raw.GetString("exp"); exp != "2026-12-21T10:15:00.000Z" {
		t.Fatalf("exp = %q", exp)
	}
}

func TestEncryptRefreshRoundTrip(t *testing.T) {
	tk := newTokens(t, loadCurrent(t).Key)
	tok, err := tk.EncryptRefresh(RefreshClaims{Sub: "a", JTI: NewJTI(), FID: NewFamilyID()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tk.DecryptRefresh(tok); err != nil {
		t.Fatal(err)
	}
	if _, err := tk.DecryptAccess(tok); err == nil {
		t.Fatal("a refresh token decrypted as access")
	}
}

// SP-BR4: the refresh token expires at the time that the caller names, and the access token reads back its `exp`.
func TestEncryptRefreshTakesTheExpiryFromTheCaller(t *testing.T) {
	tk := newTokens(t, loadCurrent(t).Key)
	want := time.Now().Add(36 * time.Hour).Truncate(time.Millisecond)
	tok, err := tk.EncryptRefresh(RefreshClaims{Sub: "a", JTI: NewJTI(), FID: NewFamilyID(), ExpiresAt: want})
	if err != nil {
		t.Fatal(err)
	}
	got, err := tk.DecryptRefresh(tok)
	if err != nil {
		t.Fatal(err)
	}
	if !got.ExpiresAt.Equal(want) {
		t.Fatalf("exp = %v, want %v", got.ExpiresAt, want)
	}
}

// SP-BR1: an expired refresh token is still authentic. ReadRefresh gives its claims so the route can name the reason;
// DecryptRefresh refuses it.
func TestReadRefreshAcceptsAnExpiredToken(t *testing.T) {
	tk := newTokens(t, loadCurrent(t).Key)
	tok, err := tk.EncryptRefresh(RefreshClaims{Sub: "a", JTI: NewJTI(), FID: NewFamilyID(), ExpiresAt: time.Now().Add(-time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tk.DecryptRefresh(tok); err == nil {
		t.Fatal("DecryptRefresh accepted an expired token")
	}
	got, err := tk.ReadRefresh(tok)
	if err != nil || got.Sub != "a" {
		t.Fatalf("ReadRefresh = %+v, %v", got, err)
	}
	access, err := tk.EncryptAccess(AccessClaims{Sub: "a"}, IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tk.ReadRefresh(access); err == nil {
		t.Fatal("ReadRefresh accepted an access token")
	}
}

func TestAccessTokenReadsBackItsExpiry(t *testing.T) {
	tk := newTokens(t, loadCurrent(t).Key)
	exp := time.Now().Add(10 * time.Minute).Truncate(time.Millisecond)
	tok, err := tk.EncryptAccess(AccessClaims{Sub: "a"}, IssueOptions{ExpiresAt: exp})
	if err != nil {
		t.Fatal(err)
	}
	got, err := tk.DecryptAccess(tok)
	if err != nil || got.ExpiresAt == nil || !got.ExpiresAt.Equal(exp) {
		t.Fatalf("claims = %+v, %v; want exp %v", got, err, exp)
	}
}

func TestIdentifiers(t *testing.T) {
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(NewJTI()) {
		t.Error("jti is not 64 hex characters")
	}
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(NewFamilyID()) {
		t.Error("family id is not 32 hex characters")
	}
	first, second := NewJTI(), NewJTI()
	if first == second {
		t.Error("jti repeats")
	}
}

// BR9, AC10: a hash that Bun.password made verifies; a wrong password fails.
func TestBunPasswordHashVerifies(t *testing.T) {
	c := loadCurrent(t)
	ok, err := VerifyPassword(c.Hash, c.Password)
	if err != nil || !ok {
		t.Fatalf("correct password: ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword(c.Hash, c.Password+"x")
	if err != nil || ok {
		t.Fatalf("wrong password: ok=%v err=%v", ok, err)
	}
}

func TestHashPasswordUsesBunParameters(t *testing.T) {
	hash, err := HashPassword("pw")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=2,p=1$") {
		t.Fatalf("hash = %q", hash)
	}
	if ok, err := VerifyPassword(hash, "pw"); err != nil || !ok {
		t.Fatalf("round trip: ok=%v err=%v", ok, err)
	}
}

func TestVerifyPasswordMalformedHash(t *testing.T) {
	ok, err := VerifyPassword("not-a-hash", "pw")
	if ok || err == nil {
		t.Fatalf("ok=%v err=%v, want false and an error", ok, err)
	}
}
