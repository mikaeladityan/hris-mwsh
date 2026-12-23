package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

const (
	loginAttemptMax       = 10
	loginIPAttemptMax     = 30
	loginAttemptWindowSec = 900 // 15 minutes
	maxUserAgent          = 500
	activityLogin         = "User logged in"
	activityLogout        = "User logged out"

	// dummyPasswordHash is verified when the email is unknown, so an unknown email costs the same time as a wrong password.
	dummyPasswordHash = "$argon2id$v=19$m=65536,t=2,p=1$in3ZgqmlC1k7r8E5eaS5cELWSzE3Y9B5AFIDNebF8yA$5ZVSHIuDDJwFObLtppPuPjnKSvLCRvuHkjF7AA5MbR0" //nolint:gosec // the hash of a random string, not a credential
)

// countScript counts one hit of a key in a fixed window. INCR and EXPIRE run in one script, so a crash can
// never leave a counter without a TTL. A key that lacks a TTL gets one on the next call. A later call never
// extends the window (issue #340).
var countScript = goredis.NewScript(`
local count = redis.call('INCR', KEYS[1])
local ttl = redis.call('TTL', KEYS[1])
if ttl < 0 then
  redis.call('EXPIRE', KEYS[1], ARGV[1])
  ttl = tonumber(ARGV[1])
end
return { count, ttl }
`)

// Device is what the request tells about the caller.
type Device struct {
	IP        string
	UserAgent string
}

// service holds the login, refresh, logout, and me logic. A function that writes more than once runs
// in one transaction under the account session lock (D14).
type service struct {
	pool   *pgxpool.Pool
	rdb    *goredis.Client
	tokens *platformauth.Tokens
	cfg    config.Config
	now    func() time.Time
	log    *slog.Logger
	// activity writes the LOGIN and LOGOUT entries (platform/activity).
	activity *activity.Writer
	// verify is the one password check of a login. A test gives a counting check (AC89).
	verify passwordVerifier
}

// passwordVerifier checks a plain password against an argon2id hash.
type passwordVerifier func(hash, plain string) (bool, error)

func newService(d deps.Deps) *service {
	s := &service{pool: d.Pool, rdb: d.Redis, tokens: d.Tokens, cfg: d.Config, now: d.Now, log: d.Logger, verify: platformauth.VerifyPassword}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	s.activity = activity.New(d.Pool, s.log)
	return s
}

func invalidCredentials() error { return httpx.Unauthorized("Invalid credentials", "") }

func hashKeyPart(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func loginAttemptKey(email, ip string) string {
	return "login_attempts:" + hashKeyPart(email+"\x00"+ip)
}
func loginIPAttemptKey(ip string) string { return "login_attempts:ip:" + hashKeyPart(ip) }

func (s *service) assertLoginRateLimit(ctx context.Context, key string, limit int64) error {
	res, err := countScript.Run(ctx, s.rdb, []string{key}, loginAttemptWindowSec).Slice()
	if err != nil {
		return fmt.Errorf("auth: login counter: %w", err)
	}
	count, ok := res[0].(int64)
	if !ok {
		return fmt.Errorf("auth: login counter answered %T", res[0])
	}
	if count > limit {
		return httpx.TooManyRequests("Too many login attempts. Try again later.", "")
	}
	return nil
}

func isActive(status store.STATUS) bool { return status == store.STATUSACTIVE }

// tokenIssuedAt is the `iat` of a token issued now, from the Postgres clock (BR4b). Call it in the transaction
// that holds the account lock. An absent account row gives the host clock: the caller refuses the token then.
func (s *service) tokenIssuedAt(ctx context.Context, q *store.Queries, accountID string) (time.Time, error) {
	ms, err := q.AccountTokenIssuedAt(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.now(), nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("auth: token issue time: %w", err)
	}
	return time.UnixMilli(int64(math.Round(ms))), nil
}

func utcTimestamp(t time.Time) pgtype.Timestamp { return pgtype.Timestamp{Time: t.UTC(), Valid: true} }

func (s *service) refreshExpiry() time.Time {
	return s.now().Add(time.Duration(s.cfg.RefreshTokenTTLSec) * time.Second)
}

func (s *service) insertRefreshToken(ctx context.Context, q *store.Queries, jti, familyID, accountID string, expiresAt time.Time, dev Device) (string, error) {
	return q.InsertRefreshToken(ctx, store.InsertRefreshTokenParams{
		Jti: jti, FamilyID: familyID, AccountID: accountID,
		ExpiresAt: utcTimestamp(expiresAt),
		UserAgent: db.TextOrNull(dev.UserAgent), Ip: db.TextOrNull(dev.IP),
	})
}

// sessionUser is the session shape of login and refresh: `role` is the Role slug, `position` and `division` are
// the master names.
func sessionUser(row store.GetSessionAccountRow) contract.AuthSessionUser {
	perms := row.Permissions
	if perms == nil {
		perms = []string{}
	}
	return contract.AuthSessionUser{
		Id:          row.ID,
		Email:       &row.Email,
		Status:      contract.Status(row.Status),
		Role:        row.RoleSlug,
		Position:    contract.MasterRef{Name: row.PositionName, Slug: row.PositionSlug},
		Division:    contract.MasterRef{Name: row.DivisionName, Slug: row.DivisionSlug},
		Permissions: perms,
		IsSystem:    row.IsSystem,
		Profile:     profileOf(row),
		// BR23: the web app sends a flagged session to the change-password screen.
		MustChangePassword: &row.MustChangePassword,
	}
}

func profileOf(row store.GetSessionAccountRow) contract.AuthProfile {
	p := contract.AuthProfile{FirstName: row.FirstName.String}
	if row.LastName.Valid {
		p.LastName = &row.LastName.String
	}
	if row.Photo.Valid {
		p.Photo = &row.Photo.String
	}
	return p
}

// issueSession mints the token pair of a session row. issuedAt came from tokenIssuedAt under the lock.
func (s *service) issueSession(row store.GetSessionAccountRow, jti, familyID string, issuedAt time.Time) (contract.AuthSession, error) {
	user := sessionUser(row)
	access, err := s.tokens.EncryptAccess(platformauth.AccessClaims{
		Sub: row.ID, Role: user.Role, Perms: user.Permissions, IsSystem: user.IsSystem, Email: row.Email, Fid: familyID,
	}, platformauth.IssueOptions{IssuedAt: issuedAt})
	if err != nil {
		return contract.AuthSession{}, err
	}
	refresh, err := s.tokens.EncryptRefresh(platformauth.RefreshClaims{Sub: row.ID, JTI: jti, FID: familyID})
	if err != nil {
		return contract.AuthSession{}, err
	}
	return contract.AuthSession{
		User:                  user,
		AccessToken:           access,
		RefreshToken:          refresh,
		AccessTokenExpiresIn:  s.cfg.AccessTokenTTLSec,
		RefreshTokenExpiresIn: s.cfg.RefreshTokenTTLSec,
	}, nil
}

// logActivity writes one LOGIN or LOGOUT entry. It is fail-safe: a failure is logged and never breaks the request.
func (s *service) logActivity(ctx context.Context, email, kind, description string) {
	if err := s.activity.LogFor(ctx, email, kind, description); err != nil {
		s.log.ErrorContext(ctx, "failed to write activity log", "activity", kind, "error", err.Error())
	}
}

// Login checks the credentials and opens a session: one refresh token row in a new family. The identifier is an
// email, an employee number, or a username in any case (employee BR43, BR58). Its canonical form is the key of the
// rate limit and of the lookup, so every spelling shares one counter and one account.
func (s *service) Login(ctx context.Context, identifier, password string, dev Device) (contract.AuthSession, error) {
	identifier = accountadmin.LoginIdentifier(accountadmin.KindEmail, identifier)
	attemptKey := loginAttemptKey(identifier, dev.IP)
	if err := s.assertLoginRateLimit(ctx, attemptKey, loginAttemptMax); err != nil {
		return contract.AuthSession{}, err
	}
	if err := s.assertLoginRateLimit(ctx, loginIPAttemptKey(dev.IP), loginIPAttemptMax); err != nil {
		return contract.AuthSession{}, err
	}

	cred, err := store.New(s.pool).FindCredentialByIdentifier(ctx, identifier)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return contract.AuthSession{}, fmt.Errorf("auth: find account: %w", err)
	}
	hash := dummyPasswordHash
	if found {
		hash = cred.Password
	}
	// A hash that cannot be read is a failed sign-in, never a pass (BR9).
	valid, _ := s.verify(hash, password)
	if !found || !isActive(cred.Status) || !valid {
		return contract.AuthSession{}, invalidCredentials()
	}

	jti, familyID, expiresAt := platformauth.NewJTI(), platformauth.NewFamilyID(), s.refreshExpiry()
	var (
		session contract.AuthSession
		actor   string
	)
	// D14: the password check above is slow and runs outside the lock. The token is created under the account lock
	// that suspend, password reset, role change, and refresh take, after the account is read again. A change that
	// committed in between is seen here, and no token is created for it. The Role is read and the issue time is
	// taken under the lock (L168): a role change that waits for the lock takes its revocation time after `iat`.
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccountSessions(ctx, cred.ID); err != nil {
			return err
		}
		row, err := q.GetSessionAccount(ctx, cred.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!isActive(row.Status) || row.Password != cred.Password)) {
			return invalidCredentials()
		}
		if err != nil {
			return err
		}
		actor = row.Email
		issuedAt, err := s.tokenIssuedAt(ctx, q, row.ID)
		if err != nil {
			return err
		}
		if _, err := s.insertRefreshToken(ctx, q, jti, familyID, row.ID, expiresAt, dev); err != nil {
			return err
		}
		session, err = s.issueSession(row, jti, familyID, issuedAt)
		return err
	})
	if err != nil {
		return contract.AuthSession{}, err
	}

	// Reset the attempt counter only for a login that produced a session.
	if err := s.rdb.Del(ctx, attemptKey).Err(); err != nil {
		s.log.WarnContext(ctx, "could not reset the login counter", "error", err.Error())
	}
	// The account email is the actor name, also for a login by number or username (the placeholder is unique).
	s.logActivity(ctx, actor, activity.Login, activityLogin)
	return session, nil
}

// RefreshResult is the data of a refresh: exactly AuthSession, as the locked contract says.
type RefreshResult = contract.AuthSession

// Refresh rotates the refresh token. A token that was rotated or revoked already is reuse: the whole family
// is revoked (OWASP refresh token rotation).
func (s *service) Refresh(ctx context.Context, raw string, dev Device) (RefreshResult, error) {
	if raw == "" {
		return RefreshResult{}, httpx.Unauthorized("Refresh token required", "")
	}
	claims, err := s.tokens.DecryptRefresh(raw)
	if err != nil {
		s.log.DebugContext(ctx, "refresh token decryption failed")
		return RefreshResult{}, httpx.Unauthorized("Invalid refresh token", "")
	}
	rec, err := store.New(s.pool).GetRefreshTokenByJTI(ctx, claims.JTI)
	if errors.Is(err, pgx.ErrNoRows) {
		return RefreshResult{}, httpx.Unauthorized("Refresh token not recognized", "")
	}
	if err != nil {
		return RefreshResult{}, fmt.Errorf("auth: read refresh token: %w", err)
	}
	// Reject a token at or before the exact expiry boundary.
	if !rec.ExpiresAt.Time.UTC().After(s.now()) {
		return RefreshResult{}, httpx.Unauthorized("Refresh token expired", "")
	}

	newJTI, newExpiry := platformauth.NewJTI(), s.refreshExpiry()
	var (
		reuse     bool
		row       store.GetSessionAccountRow
		haveRow   bool
		issuedAt  time.Time
		activeRow bool
	)
	// C2: the atomic rotate inside one transaction prevents a race between two refresh calls. The update guards on
	// revoked_at and replaced_by_id; 0 rows means the token was used already: reuse. The reuse revocation commits.
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// D14: rotation, logout, and every revocation of this account take the same lock.
		if err := q.LockAccountSessions(ctx, rec.AccountID); err != nil {
			return err
		}
		n, err := q.RevokeCurrentRefreshToken(ctx, claims.JTI)
		if err != nil {
			return err
		}
		if n == 0 {
			if _, err := q.RevokeRefreshFamily(ctx, claims.FID); err != nil {
				return err
			}
			reuse = true
			return nil
		}
		// L168: read the Role and take the issue time under the account lock.
		row, err = q.GetSessionAccount(ctx, rec.AccountID)
		haveRow = err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if issuedAt, err = s.tokenIssuedAt(ctx, q, rec.AccountID); err != nil {
			return err
		}
		newID, err := s.insertRefreshToken(ctx, q, newJTI, claims.FID, rec.AccountID, newExpiry, dev)
		if err != nil {
			return err
		}
		activeRow = haveRow && isActive(row.Status)
		return q.SetRefreshTokenReplacedBy(ctx, store.SetRefreshTokenReplacedByParams{ID: rec.ID, ReplacedByID: db.TextOrNull(newID)})
	})
	if err != nil {
		return RefreshResult{}, err
	}
	if reuse {
		return RefreshResult{}, httpx.Unauthorized("Refresh token reuse detected", "")
	}
	if !activeRow {
		// The account is suspended or gone: the family ends.
		err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
			q := store.New(tx)
			if err := q.LockAccountSessions(ctx, rec.AccountID); err != nil {
				return err
			}
			_, err := q.RevokeRefreshFamily(ctx, claims.FID)
			return err
		})
		if err != nil {
			return RefreshResult{}, err
		}
		return RefreshResult{}, invalidCredentials()
	}

	session, err := s.issueSession(row, newJTI, claims.FID, issuedAt)
	if err != nil {
		return RefreshResult{}, err
	}
	return session, nil
}

// Logout revokes the whole family of the refresh token and returns the email of the account for the
// activity log. It returns "" when nothing changed: no token, a token it cannot read, a token of another
// family state, or a stale rotated token of a family that still has a live row. It is idempotent.
func (s *service) Logout(ctx context.Context, raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	// M3: only a decode error is "already logged out". A database failure propagates: the user must know.
	claims, err := s.tokens.DecryptRefresh(raw)
	if err != nil {
		s.log.DebugContext(ctx, "refresh token decryption failed")
		return "", nil
	}
	q := store.New(s.pool)
	// Only the family and the account that the authentic token names are ever touched.
	owns := func(r store.GetRefreshTokenByJTIRow) bool {
		return r.FamilyID == claims.FID && r.AccountID == claims.Sub
	}
	current := func(r store.GetRefreshTokenByJTIRow) bool {
		return owns(r) && !r.RevokedAt.Valid && !r.ReplacedByID.Valid && r.ExpiresAt.Time.UTC().After(s.now())
	}

	// The repair condition (r5-g1-F1): the token is authentic, its own row is current, and the family is revoked
	// whether or not a refresh rotated the token first. A rotated token of a family that still has a live row changes
	// nothing: a stale token must not end the live session. The early read takes no lock; the transaction decides.
	rec, err := q.GetRefreshTokenByJTI(ctx, claims.JTI)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("auth: read refresh token: %w", err)
	}
	if !current(rec) {
		return "", nil
	}

	var email string
	// D14 (b6-F1): serialize with refresh and every other revocation of this account, then read the token again.
	// A refresh that committed while this request waited has rotated the token: the logout still applies to its
	// family, because the token was current when the request arrived.
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccountSessions(ctx, rec.AccountID); err != nil {
			return err
		}
		again, err := q.GetRefreshTokenByJTI(ctx, claims.JTI)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !owns(again) || !again.ExpiresAt.Time.UTC().After(s.now()) {
			return nil
		}
		accountEmail, err := q.GetAccountEmail(ctx, rec.AccountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// C3: revoke instead of delete. Reuse detection needs the row until it expires; the cleanup job deletes it later.
		n, err := q.RevokeAccountRefreshFamily(ctx, store.RevokeAccountRefreshFamilyParams{FamilyID: rec.FamilyID, AccountID: rec.AccountID})
		if err != nil {
			return err
		}
		// Under the lock, 0 rows means an earlier request revoked the family: this is not a second LOGOUT event.
		if n > 0 {
			email = accountEmail
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return email, nil
}

// Me answers the session of an account. In an act-as session the account is the target.
func (s *service) Me(ctx context.Context, accountID string) (contract.ResponseAuthMe, error) {
	row, err := store.New(s.pool).GetSessionAccount(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !isActive(row.Status)) {
		return contract.ResponseAuthMe{}, invalidCredentials()
	}
	if err != nil {
		return contract.ResponseAuthMe{}, fmt.Errorf("auth: read account: %w", err)
	}
	user := sessionUser(row)
	var out contract.ResponseAuthMe
	out.Account.Id = row.ID
	out.Account.Email = row.Email
	out.Account.Status = user.Status
	out.Account.Role = user.Role
	out.Account.Position = &user.Position
	out.Account.Division = &user.Division
	out.Account.Permissions = user.Permissions
	out.Account.IsSystem = &user.IsSystem
	out.Account.Profile = user.Profile
	out.Account.MustChangePassword = user.MustChangePassword
	out.Account.CreatedAt = jsontime.Format(row.CreatedAt.Time)
	// schedule BR26: the employee of the account, or null. The web picks the landing shell by it; it is no permission.
	employeeID, err := store.New(s.pool).GetEmployeeIDOfAccount(ctx, accountID)
	switch {
	case err == nil:
		out.Account.EmployeeId = &employeeID
	case !errors.Is(err, pgx.ErrNoRows):
		return contract.ResponseAuthMe{}, fmt.Errorf("auth: read employee of account: %w", err)
	}
	return out, nil
}

// refreshRateLimitAccount returns the account of a live refresh token, or "" when the token is revoked,
// rotated, expired, or of an inactive account. A revoked credential must not spend the active account's quota.
func (s *service) refreshRateLimitAccount(ctx context.Context, claims platformauth.RefreshClaims) string {
	id, err := store.New(s.pool).ActiveRefreshRateLimitAccount(ctx, store.ActiveRefreshRateLimitAccountParams{
		Jti: claims.JTI, AccountID: claims.Sub, FamilyID: claims.FID,
	})
	if err != nil {
		return ""
	}
	return id
}
