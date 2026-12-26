package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const (
	loginAttemptMax       = 10
	loginIPAttemptMax     = 30
	loginAttemptWindowSec = 900 // 15 minutes
	activityLogin         = "User logged in"
	activityLogout        = "User logged out"

	// graceWindow is the time after a rotation in which the previous refresh token may be presented again by the same
	// attempt (SP-BR6). It is a code invariant, not a Settings key: a longer window is a security change.
	graceWindow = 60 * time.Second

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
type Device = devicesession.Device

// service holds the login, refresh, logout, and me logic. A function that writes more than once runs
// in one transaction under the account session lock (D14).
type service struct {
	pool   *pgxpool.Pool
	rdb    *goredis.Client
	tokens *platformauth.Tokens
	cfg    config.Config
	now    func() time.Time
	// decide reads the decision time of a refresh under the account lock: the Postgres clock, rounded to the
	// millisecond (SR-BR2). A test replaces it.
	decide func(ctx context.Context, d devicesession.DBTX) (time.Time, error)
	log    *slog.Logger
	// activity writes the LOGIN and LOGOUT entries (platform/activity).
	activity *activity.Writer
	// reader resolves the two Settings keys of the session limits (platform/authsettings).
	reader *settings.Reader
	// issuer mints the token pair of a device session.
	issuer devicesession.Issuer
	// pusher adds a Web Push job to the reuse notification. It may be nil: rows only.
	pusher *notify.Pusher
	// verify is the one password check of a login. A test gives a counting check (AC89).
	verify passwordVerifier
	// afterFirstRead runs in Refresh after the first read of the token row and before the account lock. Only a test
	// sets it: it removes the row in the gap between the two reads (SR-AC8).
	afterFirstRead func(ctx context.Context)
	// links writes the account link table (platform/accountlink). A test gives a fixed clock.
	links *accountlink.Links
	// limiter counts the redeems per client IP (AA-BR6).
	limiter *accountlink.Limiter
}

// passwordVerifier checks a plain password against an argon2id hash.
type passwordVerifier func(hash, plain string) (bool, error)

func newService(d deps.Deps) *service {
	s := &service{pool: d.Pool, rdb: d.Redis, tokens: d.Tokens, cfg: d.Config, now: d.Now, decide: devicesession.DecisionTime, log: d.Logger, pusher: d.Pusher, verify: platformauth.VerifyPassword}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	s.activity = activity.New(d.Pool, s.log)
	s.reader = settings.NewReader()
	s.links = accountlink.New()
	s.limiter = accountlink.NewLimiter(d.Redis)
	s.issuer = devicesession.Issuer{Tokens: d.Tokens, AccessTTL: time.Duration(d.Config.AccessTokenTTLSec) * time.Second}
	return s
}

func invalidCredentials() *httpx.AppError { return httpx.Unauthorized("Invalid credentials", "") }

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

// isActive takes the status of any store package: each sqlc package has its own STATUS type.
func isActive[S ~string](status S) bool { return status == "ACTIVE" }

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

	var (
		session contract.AuthSession
		actor   string
	)
	// D14: the password check above is slow and runs outside the lock. The token is created under the account lock
	// that suspend, password reset, role change, and refresh take, after the account is read again. A change that
	// committed in between is seen here, and no token is created for it. The Role is read and the issue time is
	// taken under the lock (L168): a role change that waits for the lock takes its revocation time after `iat`.
	// The session row, its first refresh row, and the limits are one unit: Open writes them (SP-BR7).
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccountSessions(ctx, cred.ID); err != nil {
			return err
		}
		row, err := devicesession.Account(ctx, tx, cred.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!isActive(row.Status) || row.Password != cred.Password)) {
			return invalidCredentials()
		}
		if err != nil {
			return err
		}
		actor = row.Email
		now := s.now()
		limits, err := authsettings.ReadLimits(ctx, s.reader, tx, now)
		if err != nil {
			return err
		}
		session, err = s.issuer.Open(ctx, tx, row, devicesession.OpenInput{Now: now, Limits: limits, Device: dev})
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

// endedError is the 401 of a session that ended: the code follows the end reason (flow.md → What the user sees when a
// session ends). The messages of the three older cases keep their text.
func endedError(reason string) *httpx.AppError {
	switch reason {
	case devicesession.ReasonIdle:
		return httpx.Unauthorized("Refresh token expired", "SESSION_IDLE_EXPIRED")
	case devicesession.ReasonAbsolute:
		return httpx.Unauthorized("Session reached its time limit", "SESSION_ABSOLUTE_EXPIRED")
	case devicesession.ReasonReuse:
		return httpx.Unauthorized("Refresh token reuse detected", "SESSION_REUSE")
	case devicesession.ReasonRemote:
		return httpx.Unauthorized("Session ended from another device", "SESSION_REMOTE_ENDED")
	case devicesession.ReasonPasswordChanged:
		return httpx.Unauthorized("Password changed", "SESSION_PASSWORD_CHANGED")
	}
	return httpx.Unauthorized("Session ended", "SESSION_ENDED")
}

// endActivity is the activity text of a session that a refresh ended (SP-BR20). It names the reason only.
var endActivity = map[string]string{
	devicesession.ReasonReuse:           "Session ended by reuse detection",
	devicesession.ReasonIdle:            "Session ended by the idle limit",
	devicesession.ReasonAbsolute:        "Session ended by the absolute limit",
	devicesession.ReasonAccountInactive: "Session ended by an inactive account",
}

// attemptHash is sha256(attemptId) in lower-case hexadecimal: the value that a rotation stores on the replacement row.
func attemptHash(attemptID string) string {
	if attemptID == "" {
		return ""
	}
	return hashKeyPart(attemptID)
}

// refreshState is what one Refresh call decides inside its transaction.
type refreshState struct {
	result RefreshResult
	// denied is the 401 to answer after the transaction committed. The transaction commits first when the state
	// changed (a session ended), so the end is never lost.
	denied *httpx.AppError
	// ended names the reason when this call ended the session, so the caller writes the activity entry in the same transaction.
	ended string
	label string
	// at is the decision time of the refresh that ended the session (SR-BR2). The push settings version of the end
	// notification is picked by its date, never by the host clock.
	at time.Time
}

func notRecognized() *httpx.AppError { return httpx.Unauthorized("Refresh token not recognized", "") }

// rowGone answers a readable token whose refresh row no longer exists (SR-BR4). The cleanup deleted the row and its
// session, so the session ended: SESSION_ENDED. A token of a missing or inactive account has no code (SR-BR4): the
// account delete removed the rows, and an inactive account has no session to report. The error is the 401, or a read error.
func rowGone(ctx context.Context, d devicesession.DBTX, claims platformauth.RefreshClaims) error {
	active, err := accountIsActive(ctx, d, claims.Sub)
	switch {
	case err != nil:
		return fmt.Errorf("auth: read account of a deleted token row: %w", err)
	case active:
		// The code is SESSION_ENDED; the message keeps its old text, as the contract says (T12 F1).
		return httpx.Unauthorized("Refresh token not recognized", "SESSION_ENDED")
	}
	return notRecognized()
}

// accountIsActive reads the account status. A missing account is not active and is no error.
func accountIsActive(ctx context.Context, d devicesession.DBTX, id string) (bool, error) {
	acc, err := devicesession.Account(ctx, d, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return isActive(acc.Status), nil
}

func pgTime(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// Refresh rotates the refresh token of a device session (flow.md → Refresh with a grace time). It decides, in this
// order and under the account lock: the session ended, the absolute end passed, the token state (live, rotated, other).
// A live token rotates. The previous token gets grace only for the attempt that rotated it, within 60 s (SP-BR6). Any
// other rotated token is reuse: the whole session ends (OWASP refresh token rotation, RFC 9700 §4.14.2).
func (s *service) Refresh(ctx context.Context, raw, attemptID string, dev Device) (RefreshResult, error) {
	if raw == "" {
		return RefreshResult{}, httpx.Unauthorized("Refresh token required", "")
	}
	// ReadRefresh checks the encryption and the type, not the expiry: the row decides idle and absolute, so the answer names the reason.
	claims, err := s.tokens.ReadRefresh(raw)
	if err != nil {
		s.log.DebugContext(ctx, "refresh token decryption failed")
		return RefreshResult{}, httpx.Unauthorized("Invalid refresh token", "")
	}
	rec, err := store.New(s.pool).GetRefreshTokenByJTI(ctx, claims.JTI)
	if errors.Is(err, pgx.ErrNoRows) {
		return RefreshResult{}, rowGone(ctx, s.pool, claims)
	}
	if err != nil {
		return RefreshResult{}, fmt.Errorf("auth: read refresh token: %w", err)
	}
	// SR-BR4: a row of another account or family is no proof about this token. Nothing changes: the row and its session stay.
	if rec.AccountID != claims.Sub || rec.FamilyID != claims.FID {
		return RefreshResult{}, notRecognized()
	}
	if s.afterFirstRead != nil {
		s.afterFirstRead(ctx)
	}

	var st refreshState
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		// D14: rotation, logout, and every revocation of this account take the same lock.
		if err := store.New(tx).LockAccountSessions(ctx, rec.AccountID); err != nil {
			return err
		}
		var err error
		st, err = s.decideRefresh(ctx, tx, claims, attemptID, dev)
		if err != nil || st.ended == "" {
			return err
		}
		// SR-BR3: the end, its activity entry, its notification, and its push job commit together or not at all.
		return s.recordEnd(ctx, tx, rec.AccountID, st)
	})
	if err != nil {
		return RefreshResult{}, err
	}
	if st.denied != nil {
		return RefreshResult{}, st.denied
	}
	return st.result, nil
}

// decideRefresh runs under the account lock. A returned error rolls the transaction back; a denial in refreshState
// commits what it changed.
func (s *service) decideRefresh(ctx context.Context, tx pgx.Tx, claims platformauth.RefreshClaims, attemptID string, dev Device) (refreshState, error) {
	q := store.New(tx)
	// SR-BR2: one clock read under the account lock. Every compare and write of this refresh uses it.
	now, err := s.decide(ctx, tx)
	if err != nil {
		return refreshState{}, err
	}
	// The token is read again under the lock: a refresh that waited for it may have rotated the token.
	cur, err := q.GetRefreshTokenByJTI(ctx, claims.JTI)
	if errors.Is(err, pgx.ErrNoRows) {
		// Nothing changed: the answer is the 401, and the transaction rolls back.
		return refreshState{}, rowGone(ctx, tx, claims)
	}
	if err == nil && (cur.AccountID != claims.Sub || cur.FamilyID != claims.FID) {
		return refreshState{denied: notRecognized()}, nil
	}
	if err != nil {
		return refreshState{}, fmt.Errorf("auth: read refresh token: %w", err)
	}
	sess, err := q.GetAuthSessionByFamily(ctx, cur.FamilyID)
	if errors.Is(err, pgx.ErrNoRows) {
		// A family that the backfill skipped: no row means no session (data.md → Rollback).
		// SR-BR4: an inactive or missing account has no session to report, so its answer has no session code.
		active, err := accountIsActive(ctx, tx, claims.Sub)
		if err != nil {
			return refreshState{}, fmt.Errorf("auth: read account of a missing session: %w", err)
		}
		if !active {
			return refreshState{denied: notRecognized()}, nil
		}
		return refreshState{denied: endedError("")}, nil
	}
	if err != nil {
		return refreshState{}, fmt.Errorf("auth: read session: %w", err)
	}
	if sess.EndedAt.Valid {
		// Nothing is forgiven after an end: any token of an ended session answers its reason.
		return refreshState{denied: endedError(sess.EndReason.String)}, nil
	}
	limits, err := authsettings.ReadLimits(ctx, s.reader, tx, now)
	if err != nil {
		return refreshState{}, err
	}
	// A lowered absolute limit applies at the next refresh (SP-BR3). A raised limit never extends a session whose own end is earlier.
	absoluteEnd := devicesession.EarlierOf(sess.AbsoluteExpiresAt.Time, sess.StartedAt.Time.Add(limits.Absolute()))
	if !now.Before(absoluteEnd) {
		return s.endSession(ctx, q, cur, sess, devicesession.ReasonAbsolute, now)
	}

	switch {
	case !cur.RevokedAt.Valid && !cur.ReplacedByID.Valid:
		// The idle end is the earlier of the row expiry and last use + the idle limit now: a lowered limit applies at
		// the next refresh (SP-BR3). A raised limit never extends a row that expires earlier.
		// An old API rotates without a write to auth_sessions, so last_seen_at can be older than the live row. The row
		// was written by the last rotation: the later of the two is the last trusted use (retro sp-r1-r1-s0-F1).
		lastUse := sess.LastSeenAt.Time
		if rowAt := cur.CreatedAt.Time.UTC(); rowAt.After(lastUse) {
			lastUse = rowAt
		}
		idleEnd := devicesession.EarlierOf(cur.ExpiresAt.Time.UTC(), lastUse.Add(limits.Idle()))
		if !idleEnd.After(now) {
			return s.endSession(ctx, q, cur, sess, devicesession.ReasonIdle, now)
		}
		return s.rotate(ctx, tx, q, cur, sess, rotation{attemptID: attemptID, dev: dev, now: now, limits: limits, absoluteEnd: absoluteEnd})
	case cur.RevokedAt.Valid && cur.ReplacedByID.Valid:
		ok, err := s.graceApplies(ctx, q, cur, attemptID, now)
		if err != nil {
			// A read failure is no proof of reuse: roll back and let the BFF retry with the same attemptId (SP-BR6).
			return refreshState{}, fmt.Errorf("auth: read replacement token: %w", err)
		}
		if ok {
			return s.grace(ctx, tx, q, cur, rotation{now: now, absoluteEnd: absoluteEnd})
		}
	}
	return s.endSession(ctx, q, cur, sess, devicesession.ReasonReuse, now)
}

// graceApplies is the whole rule of SP-BR6 for a rotated token T1. All four must hold: the retry carries an attemptId;
// T1 rotated at most 60 s ago (inclusive; one clock for both times); the replacement T2 is live and was not rotated; and
// the hash of the attemptId equals the hash that the rotation stored on T2. Every other presentation of T1 is reuse. This is
// not "accept the previous token": a holder of T1 alone has no attemptId. A missing T2 row is "no grace". Any other read
// error is returned: it is no proof of reuse, so the caller rolls back and the session stays live.
func (s *service) graceApplies(ctx context.Context, q *store.Queries, t1 store.GetRefreshTokenByJTIRow, attemptID string, now time.Time) (bool, error) {
	hash := attemptHash(attemptID)
	if hash == "" {
		return false, nil
	}
	if now.Sub(t1.RevokedAt.Time.UTC()) > graceWindow {
		return false, nil
	}
	t2, err := q.GetRefreshTokenByID(ctx, t1.ReplacedByID.String)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if t2.FamilyID != t1.FamilyID || t2.RevokedAt.Valid || t2.ReplacedByID.Valid || !t2.ExpiresAt.Time.UTC().After(now) {
		return false, nil
	}
	return t2.RotationAttemptHash.Valid && subtle.ConstantTimeCompare([]byte(hash), []byte(t2.RotationAttemptHash.String)) == 1, nil
}

// endSession revokes the family and ends the session row with the reason, in the caller's transaction (SP-BR5).
func (s *service) endSession(ctx context.Context, q *store.Queries, cur store.GetRefreshTokenByJTIRow, sess store.GetAuthSessionByFamilyRow, reason string, now time.Time) (refreshState, error) {
	if _, err := q.RevokeRefreshFamily(ctx, store.RevokeRefreshFamilyParams{RevokedAt: devicesession.UTC(now), FamilyID: cur.FamilyID}); err != nil {
		return refreshState{}, err
	}
	if _, err := q.EndAuthSession(ctx, store.EndAuthSessionParams{
		EndedAt: pgTime(now), EndReason: db.TextOrNull(reason), FamilyID: cur.FamilyID,
	}); err != nil {
		return refreshState{}, err
	}
	denied := endedError(reason)
	if reason == devicesession.ReasonAccountInactive {
		denied = invalidCredentials()
	}
	return refreshState{denied: denied, ended: reason, label: sess.DeviceLabel, at: now}, nil
}

// rotation holds what the rotate and the grace answer need beyond the token rows.
type rotation struct {
	attemptID   string
	dev         Device
	now         time.Time
	limits      authsettings.Limits
	absoluteEnd time.Time
}

// rotate revokes the live token T1 and inserts the replacement T2 with the hash of this attempt (SP-BR4, SP-BR6).
func (s *service) rotate(ctx context.Context, tx pgx.Tx, q *store.Queries, cur store.GetRefreshTokenByJTIRow, sess store.GetAuthSessionByFamilyRow, r rotation) (refreshState, error) {
	// L168: read the Role and take the issue time under the account lock.
	row, err := devicesession.Account(ctx, tx, cur.AccountID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return refreshState{}, err
	}
	if errors.Is(err, pgx.ErrNoRows) || !isActive(row.Status) {
		// The account is suspended or gone: the session ends.
		return s.endSession(ctx, q, cur, sess, devicesession.ReasonAccountInactive, r.now)
	}
	n, err := q.RevokeCurrentRefreshToken(ctx, store.RevokeCurrentRefreshTokenParams{RevokedAt: devicesession.UTC(r.now), Jti: cur.Jti})
	if err != nil {
		return refreshState{}, err
	}
	if n == 0 {
		return s.endSession(ctx, q, cur, sess, devicesession.ReasonReuse, r.now)
	}
	issuedAt, err := devicesession.IssuedAtFrom(ctx, tx, cur.AccountID, r.now)
	if err != nil {
		return refreshState{}, err
	}
	newJTI := platformauth.NewJTI()
	newExpiry := devicesession.EarlierOf(r.now.Add(r.limits.Idle()), r.absoluteEnd)
	newID, err := devicesession.InsertRotatedRefreshToken(ctx, tx, devicesession.RefreshRow{
		JTI: newJTI, FamilyID: cur.FamilyID, AccountID: cur.AccountID, ExpiresAt: newExpiry, Device: r.dev, AttemptHash: attemptHash(r.attemptID),
	}, r.now)
	if err != nil {
		return refreshState{}, err
	}
	if err := q.SetRefreshTokenReplacedBy(ctx, store.SetRefreshTokenReplacedByParams{ID: cur.ID, ReplacedByID: db.TextOrNull(newID)}); err != nil {
		return refreshState{}, err
	}
	if err := q.TouchAuthSession(ctx, store.TouchAuthSessionParams{LastSeenAt: pgTime(r.now), LastIp: db.TextOrNull(r.dev.IP), FamilyID: cur.FamilyID}); err != nil {
		return refreshState{}, err
	}
	session, err := s.issuer.Issue(row, newJTI, cur.FamilyID, devicesession.Times{Now: r.now, IssuedAt: issuedAt, RefreshExpiresAt: newExpiry, AbsoluteEnd: r.absoluteEnd})
	return refreshState{result: session}, err
}

// grace answers the retry of the attempt that rotated T1: the same replacement T2, re-encrypted from its row, with a
// new access token. It opens no row, so two parallel retries cannot fork the family (SP-AB12).
func (s *service) grace(ctx context.Context, tx pgx.Tx, q *store.Queries, t1 store.GetRefreshTokenByJTIRow, r rotation) (refreshState, error) {
	t2, err := q.GetRefreshTokenByID(ctx, t1.ReplacedByID.String)
	if err != nil {
		return refreshState{}, err
	}
	row, err := devicesession.Account(ctx, tx, t1.AccountID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return refreshState{}, err
	}
	if errors.Is(err, pgx.ErrNoRows) || !isActive(row.Status) {
		return refreshState{denied: invalidCredentials()}, nil
	}
	issuedAt, err := devicesession.IssuedAtFrom(ctx, tx, t1.AccountID, r.now)
	if err != nil {
		return refreshState{}, err
	}
	expires := t2.ExpiresAt.Time.UTC()
	session, err := s.issuer.Issue(row, t2.Jti, t2.FamilyID, devicesession.Times{Now: r.now, IssuedAt: issuedAt, RefreshExpiresAt: expires, AbsoluteEnd: r.absoluteEnd})
	return refreshState{result: session}, err
}

// recordEnd writes what belongs to an end that a refresh made, in the transaction of that end: the activity entry, and
// for reuse one notification row with its push job (SR-BR3, SP-BR5, SP-BR20; J02). An error rolls the whole end back:
// the answer is 500, and the next presentation of the token ends the session again. An account that is gone is such
// an error: the end never commits without its activity entry.
func (s *service) recordEnd(ctx context.Context, tx pgx.Tx, accountID string, st refreshState) error {
	email, err := store.New(tx).GetAccountEmail(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		// The account is gone: the entry has no actor email. The end must not commit without its entry (SR-BR3).
		return fmt.Errorf("auth: the account of an ended session is gone: %w", err)
	}
	if err != nil {
		return fmt.Errorf("auth: read the account of an ended session: %w", err)
	}
	if text, ok := endActivity[st.ended]; ok {
		if err := s.activity.LogAsTx(ctx, tx, email, "", activity.Logout, text); err != nil {
			return fmt.Errorf("auth: write the end activity: %w", err)
		}
	}
	if st.ended != devicesession.ReasonReuse {
		return nil
	}
	if err := s.pusher.InsertAndPush(ctx, tx, st.at, []string{accountID},
		"Sesi dihentikan demi keamanan", "Sesi di "+st.label+" dihentikan demi keamanan.", "/me"); err != nil {
		return fmt.Errorf("auth: write the reuse notification: %w", err)
	}
	return nil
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
		now := s.now()
		n, err := q.RevokeAccountRefreshFamily(ctx, store.RevokeAccountRefreshFamilyParams{
			RevokedAt: devicesession.UTC(now), FamilyID: rec.FamilyID, AccountID: rec.AccountID,
		})
		if err != nil {
			return err
		}
		// Under the lock, 0 rows means an earlier request revoked the family: this is not a second LOGOUT event.
		if n > 0 {
			email = accountEmail
			// SP-BR20: the session row ends in the same transaction as the revoke, so reason and state agree.
			_, err = q.EndAuthSession(ctx, store.EndAuthSessionParams{
				EndedAt: pgTime(now), EndReason: db.TextOrNull(devicesession.ReasonLogout), FamilyID: rec.FamilyID,
			})
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return email, nil
}

// Me answers the session of an account. In an act-as session the account is the target.
func (s *service) Me(ctx context.Context, accountID string) (contract.ResponseAuthMe, error) {
	row, err := devicesession.Account(ctx, s.pool, accountID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !isActive(row.Status)) {
		return contract.ResponseAuthMe{}, invalidCredentials()
	}
	if err != nil {
		return contract.ResponseAuthMe{}, fmt.Errorf("auth: read account: %w", err)
	}
	user := devicesession.SessionUser(row)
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
