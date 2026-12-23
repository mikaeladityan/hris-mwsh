// Package auth holds the PASETO v3.local tokens and the argon2id password hashes (ADR 0031 §7).
// The wire form matches the TypeScript API that it replaces: a token that API issued still decrypts here (BR9).
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"time"

	"aidanwoods.dev/go-paseto"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

var keyPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// ActClaim names the real actor of an act-as access token (ADR 0007). The other claims then name the target.
type ActClaim struct {
	Sub   string `json:"sub"`
	Email string `json:"email"`
	SID   string `json:"sid"`
}

// AccessClaims are the claims of an access token.
type AccessClaims struct {
	Sub      string
	Role     string
	Perms    []string
	IsSystem bool
	Email    string
	// Fid is the refresh token family of this login. Empty when the token names none.
	Fid string
	Act *ActClaim
	// IssuedAt is nil when the token has no `iat`: the revocation check then counts it as issued at the epoch.
	IssuedAt *time.Time
	// ExpiresAt is the `exp` claim of a token that was read. EncryptAccess ignores it: IssueOptions sets the expiry.
	ExpiresAt *time.Time
}

// RefreshClaims are the claims of a refresh token.
type RefreshClaims struct {
	Sub string
	JTI string
	FID string
	// ExpiresAt is the `exp` of the token. EncryptRefresh uses it; a zero value takes now plus the default
	// refresh lifetime. A device session sets it to the earlier of the idle limit and the absolute end (SP-BR4).
	ExpiresAt time.Time
}

// IssueOptions override the defaults of EncryptAccess. A zero field keeps the default.
type IssueOptions struct {
	// IssuedAt sets `iat`. Login and refresh take it under the account session lock (L168).
	IssuedAt time.Time
	// ExpiresAt replaces the default TTL: an act-as token ends with its session.
	ExpiresAt time.Time
}

// Tokens issues and reads the tokens of one process. It holds the key and the lifetimes.
type Tokens struct {
	key        paseto.V3SymmetricKey
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
}

// NewTokens builds a Tokens from the 64-character hexadecimal key (PASETO_LOCAL_KEY).
func NewTokens(hexKey string, accessTTL, refreshTTL time.Duration) (*Tokens, error) {
	if !keyPattern.MatchString(hexKey) {
		return nil, errors.New("auth: the PASETO key must be 32 bytes as 64 hexadecimal characters")
	}
	key, err := paseto.V3SymmetricKeyFromHex(hexKey)
	if err != nil {
		return nil, fmt.Errorf("auth: PASETO key: %w", err)
	}
	return &Tokens{key: key, accessTTL: accessTTL, refreshTTL: refreshTTL, now: time.Now}, nil
}

// iso writes the `iat` of a token. Millisecond precision matters: the revocation check compares it
// with a column of three fractional digits (ADR 0010).
func iso(t time.Time) string { return jsontime.Format(t) }

// EncryptAccess issues an access token.
func (t *Tokens) EncryptAccess(c AccessClaims, o IssueOptions) (string, error) {
	issued := o.IssuedAt
	if issued.IsZero() {
		issued = t.now()
	}
	expires := o.ExpiresAt
	if expires.IsZero() {
		expires = issued.Add(t.accessTTL)
	}
	tok := paseto.NewToken()
	perms := c.Perms
	if perms == nil {
		perms = []string{}
	}
	for key, value := range map[string]any{
		"sub": c.Sub, "role": c.Role, "perms": perms, "is_system": c.IsSystem, "email": c.Email,
	} {
		if err := tok.Set(key, value); err != nil {
			return "", fmt.Errorf("auth: claim %s: %w", key, err)
		}
	}
	if c.Fid != "" {
		tok.SetString("fid", c.Fid)
	}
	if c.Act != nil {
		if err := tok.Set("act", c.Act); err != nil {
			return "", fmt.Errorf("auth: claim act: %w", err)
		}
	}
	tok.SetString("type", "access")
	tok.SetString("iat", iso(issued))
	tok.SetString("exp", iso(expires))
	return tok.V3Encrypt(t.key, nil), nil
}

// EncryptRefresh issues a refresh token. The expiry is c.ExpiresAt, or now plus the default lifetime when it is zero.
func (t *Tokens) EncryptRefresh(c RefreshClaims) (string, error) {
	expires := c.ExpiresAt
	if expires.IsZero() {
		expires = t.now().Add(t.refreshTTL)
	}
	tok := paseto.NewToken()
	tok.SetString("sub", c.Sub)
	tok.SetString("jti", c.JTI)
	tok.SetString("fid", c.FID)
	tok.SetString("type", "refresh")
	tok.SetString("exp", iso(expires))
	return tok.V3Encrypt(t.key, nil), nil
}

func (t *Tokens) parse(raw string, checkExpiry bool) (*paseto.Token, error) {
	parser := paseto.NewParserWithoutExpiryCheck()
	if checkExpiry {
		// Only `exp` is checked. A clock a little behind the BFF must not refuse a fresh `iat`.
		parser = paseto.MakeParser([]paseto.Rule{paseto.NotExpired()})
	}
	return parser.ParseV3Local(t.key, raw, nil)
}

func readAccess(tok *paseto.Token) (AccessClaims, error) {
	if typ, err := tok.GetString("type"); err != nil || typ != "access" {
		return AccessClaims{}, errors.New("auth: not an access token")
	}
	var c AccessClaims
	var err error
	if c.Sub, err = tok.GetString("sub"); err != nil {
		return AccessClaims{}, fmt.Errorf("auth: sub: %w", err)
	}
	c.Role, _ = tok.GetString("role")
	c.Email, _ = tok.GetString("email")
	c.Fid, _ = tok.GetString("fid")
	_ = tok.Get("perms", &c.Perms)
	_ = tok.Get("is_system", &c.IsSystem)
	if _, present := tok.Claims()["act"]; present {
		var act ActClaim
		if err := tok.Get("act", &act); err != nil {
			return AccessClaims{}, fmt.Errorf("auth: act: %w", err)
		}
		c.Act = &act
	}
	if raw, present := tok.Claims()["iat"]; present {
		str, ok := raw.(string)
		if !ok {
			return AccessClaims{}, errors.New("auth: iat is not a string")
		}
		issued, err := time.Parse(time.RFC3339, str)
		if err != nil {
			return AccessClaims{}, fmt.Errorf("auth: iat: %w", err)
		}
		c.IssuedAt = &issued
	}
	if exp, err := tok.GetExpiration(); err == nil {
		c.ExpiresAt = &exp
	}
	return c, nil
}

// DecryptAccess reads a live access token. It fails for a bad, foreign, or expired token and for a refresh token.
func (t *Tokens) DecryptAccess(raw string) (AccessClaims, error) {
	tok, err := t.parse(raw, true)
	if err != nil {
		return AccessClaims{}, err
	}
	return readAccess(tok)
}

// DecryptExpiredActAs is the one read that accepts a token past its `exp`: an act-as access token,
// so the caller can end its session on the expiry path. A token that is not an act-as access token,
// or has not expired, fails.
func (t *Tokens) DecryptExpiredActAs(raw string) (AccessClaims, error) {
	tok, err := t.parse(raw, false)
	if err != nil {
		return AccessClaims{}, err
	}
	c, err := readAccess(tok)
	if err != nil {
		return AccessClaims{}, err
	}
	if c.Act == nil {
		return AccessClaims{}, errors.New("auth: not an act-as access token")
	}
	exp, err := tok.GetExpiration()
	if err != nil || exp.After(t.now()) {
		return AccessClaims{}, errors.New("auth: the token has not expired")
	}
	return c, nil
}

// DecryptRefresh reads a live refresh token.
func (t *Tokens) DecryptRefresh(raw string) (RefreshClaims, error) {
	return t.readRefresh(raw, true)
}

// ReadRefresh reads an authentic refresh token whatever its `exp`. The refresh route uses it: the database row, not
// the clock inside the token, decides the idle and absolute end, so the answer can name the reason (SP-BR1, SP-BR2).
func (t *Tokens) ReadRefresh(raw string) (RefreshClaims, error) {
	return t.readRefresh(raw, false)
}

func (t *Tokens) readRefresh(raw string, checkExpiry bool) (RefreshClaims, error) {
	tok, err := t.parse(raw, checkExpiry)
	if err != nil {
		return RefreshClaims{}, err
	}
	if typ, err := tok.GetString("type"); err != nil || typ != "refresh" {
		return RefreshClaims{}, errors.New("auth: not a refresh token")
	}
	var c RefreshClaims
	var errSub, errJTI, errFID error
	c.Sub, errSub = tok.GetString("sub")
	c.JTI, errJTI = tok.GetString("jti")
	c.FID, errFID = tok.GetString("fid")
	if err := errors.Join(errSub, errJTI, errFID); err != nil {
		return RefreshClaims{}, fmt.Errorf("auth: refresh claims: %w", err)
	}
	if exp, err := tok.GetExpiration(); err == nil {
		c.ExpiresAt = exp
	}
	return c, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand fails only when the OS has no entropy source
	}
	return hex.EncodeToString(b)
}

// NewJTI returns a refresh token ID: 32 random bytes as 64 hexadecimal characters.
func NewJTI() string { return randomHex(32) }

// NewFamilyID returns a refresh token family ID: 16 random bytes as 32 hexadecimal characters.
func NewFamilyID() string { return randomHex(16) }
