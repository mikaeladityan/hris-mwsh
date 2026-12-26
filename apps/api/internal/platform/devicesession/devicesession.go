// Package devicesession holds the device session code that the auth and me modules share (docs/modules/auth/data.md →
// Device sessions, flow.md → Session persistence): the session shape of a sign-in, the open of a new session, the end of
// every session of an account, and the device label. It is module-free (A08). The caller passes the DBTX and owns the
// transaction; the caller takes the account session lock first (D14).
package devicesession

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession/store"
)

// DBTX is a pool or a transaction.
type DBTX = store.DBTX

// AccountRow is the account with its Role, Position, Division, and profile.
type AccountRow = store.GetSessionAccountRow

// The end reasons of a session. They equal the CHECK of auth_sessions.end_reason. A role change is no reason: it keeps
// the session (SP-BR12).
const (
	ReasonLogout          = "LOGOUT"
	ReasonIdle            = "IDLE"
	ReasonAbsolute        = "ABSOLUTE"
	ReasonReuse           = "REUSE"
	ReasonPasswordChanged = "PASSWORD_CHANGED"
	ReasonAccountInactive = "ACCOUNT_INACTIVE"
	ReasonAdminReset      = "ADMIN_RESET"
	ReasonRemote          = "REMOTE"
)

// ErrNotFound means that no account matched the id.
var ErrNotFound = errors.New("devicesession: account not found")

// Account reads the session shape of an account. It returns pgx.ErrNoRows for an unknown id. The caller reads it under
// the account session lock when the result mints a token.
func Account(ctx context.Context, d DBTX, accountID string) (AccountRow, error) {
	return store.New(d).GetSessionAccount(ctx, accountID)
}

// IssuedAt is the `iat` of a token issued now, from the Postgres clock (BR4b). Call it in the transaction that holds
// the account lock. An absent account row gives fallback: the caller refuses the token then.
func IssuedAt(ctx context.Context, d DBTX, accountID string, fallback time.Time) (time.Time, error) {
	ms, err := store.New(d).AccountTokenIssuedAt(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fallback, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("devicesession: token issue time: %w", err)
	}
	return time.UnixMilli(int64(math.Round(ms))), nil
}

// DecisionTime reads the Postgres clock once, rounded to the millisecond (SR-BR2). A refresh calls it in the transaction
// that holds the account lock; every compare and write of that refresh uses the value.
func DecisionTime(ctx context.Context, d DBTX) (time.Time, error) {
	ms, err := store.New(d).DecisionClock(ctx)
	if err != nil {
		return time.Time{}, fmt.Errorf("devicesession: decision time: %w", err)
	}
	return TimeFromEpochMS(ms), nil
}

// TimeFromEpochMS converts epoch milliseconds that carry a fraction to a time, rounded to the nearest millisecond: a
// fraction of .4 rounds down and .6 rounds up (SR-BR2).
func TimeFromEpochMS(ms float64) time.Time {
	return time.UnixMilli(int64(math.Round(ms)))
}

// IssuedAtFrom is the `iat` of a token that a refresh issues at its decision time: max(decision, stamp + 1 ms) (SR-BR2).
// It reads no clock. An absent account row gives the decision time: the caller refuses the token then.
func IssuedAtFrom(ctx context.Context, d DBTX, accountID string, decision time.Time) (time.Time, error) {
	ms, err := store.New(d).AccountTokenIssuedAtFrom(ctx, store.AccountTokenIssuedAtFromParams{Decision: tstz(decision), ID: accountID})
	if errors.Is(err, pgx.ErrNoRows) {
		return decision, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("devicesession: token issue time: %w", err)
	}
	return time.UnixMilli(int64(math.Round(ms))), nil
}

// UTC is a timestamp column value: the UTC wall clock.
func UTC(t time.Time) pgtype.Timestamp { return pgtype.Timestamp{Time: t.UTC(), Valid: true} }

func tstz(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// SessionUser is the session shape of login and refresh: `role` is the Role slug, `position` and `division` are the
// master names.
func SessionUser(row AccountRow) contract.AuthSessionUser {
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
		Profile:     Profile(row),
		// BR23: the web app sends a flagged session to the change-password screen.
		MustChangePassword: &row.MustChangePassword,
	}
}

// Profile is the profile part of the session shape.
func Profile(row AccountRow) contract.AuthProfile {
	p := contract.AuthProfile{FirstName: row.FirstName.String}
	if row.LastName.Valid {
		p.LastName = &row.LastName.String
	}
	if row.Photo.Valid {
		p.Photo = &row.Photo.String
	}
	return p
}

// Times are the instants of one issue. IssuedAt came from IssuedAt under the lock; Now is the clock of the service.
type Times struct {
	Now              time.Time
	IssuedAt         time.Time
	RefreshExpiresAt time.Time
	AbsoluteEnd      time.Time
}

// Issuer mints the token pair of a session row.
type Issuer struct {
	Tokens    *platformauth.Tokens
	AccessTTL time.Duration
}

// Issue builds the AuthSession answer. The access token never outlives the absolute end (SP-BR4). The refresh token
// carries its own expiry: the earlier of the idle limit and the absolute end.
func (i Issuer) Issue(row AccountRow, jti, familyID string, t Times) (contract.AuthSession, error) {
	user := SessionUser(row)
	accessEnd := t.IssuedAt.Add(i.AccessTTL)
	if accessEnd.After(t.AbsoluteEnd) {
		accessEnd = t.AbsoluteEnd
	}
	access, err := i.Tokens.EncryptAccess(platformauth.AccessClaims{
		Sub: row.ID, Role: user.Role, Perms: user.Permissions, IsSystem: user.IsSystem, Email: row.Email, Fid: familyID,
	}, platformauth.IssueOptions{IssuedAt: t.IssuedAt, ExpiresAt: accessEnd})
	if err != nil {
		return contract.AuthSession{}, err
	}
	refresh, err := i.Tokens.EncryptRefresh(platformauth.RefreshClaims{Sub: row.ID, JTI: jti, FID: familyID, ExpiresAt: t.RefreshExpiresAt})
	if err != nil {
		return contract.AuthSession{}, err
	}
	return contract.AuthSession{
		User:         user,
		AccessToken:  access,
		RefreshToken: refresh,
		// The time that is left on the clock of the service, which the BFF counts from the moment it gets the answer. `iat`
		// comes from the Postgres clock and may differ from Now (retro s13-F1).
		AccessTokenExpiresIn:  seconds(accessEnd.Sub(t.Now)),
		RefreshTokenExpiresIn: seconds(t.RefreshExpiresAt.Sub(t.Now)),
		SessionExpiresIn:      seconds(t.AbsoluteEnd.Sub(t.Now)),
	}, nil
}

func seconds(d time.Duration) int {
	if d < 0 {
		return 0
	}
	return int(d / time.Second)
}

// RefreshRow is one refresh token row to insert.
type RefreshRow struct {
	JTI       string
	FamilyID  string
	AccountID string
	ExpiresAt time.Time
	Device    Device
	// AttemptHash is sha256(attemptId) in lower-case hexadecimal, or "" for none (SP-BR6).
	AttemptHash string
}

// InsertRefreshToken writes a refresh token row and returns its id.
func InsertRefreshToken(ctx context.Context, d DBTX, r RefreshRow) (string, error) {
	id, err := store.New(d).InsertRefreshToken(ctx, store.InsertRefreshTokenParams{
		Jti: r.JTI, FamilyID: r.FamilyID, AccountID: r.AccountID, ExpiresAt: UTC(r.ExpiresAt),
		UserAgent: db.TextOrNull(r.Device.UserAgent), Ip: db.TextOrNull(r.Device.IP),
		RotationAttemptHash: db.TextOrNull(r.AttemptHash),
	})
	if err != nil {
		return "", fmt.Errorf("devicesession: insert refresh token: %w", err)
	}
	return id, nil
}

// InsertRotatedRefreshToken writes the replacement row of a rotation with `created_at` set to the decision time of the
// refresh (SR-BR2). Login and password change use InsertRefreshToken and the column default.
func InsertRotatedRefreshToken(ctx context.Context, d DBTX, r RefreshRow, createdAt time.Time) (string, error) {
	id, err := store.New(d).InsertRotatedRefreshToken(ctx, store.InsertRotatedRefreshTokenParams{
		Jti: r.JTI, FamilyID: r.FamilyID, AccountID: r.AccountID, ExpiresAt: UTC(r.ExpiresAt), CreatedAt: UTC(createdAt),
		UserAgent: db.TextOrNull(r.Device.UserAgent), Ip: db.TextOrNull(r.Device.IP),
		RotationAttemptHash: db.TextOrNull(r.AttemptHash),
	})
	if err != nil {
		return "", fmt.Errorf("devicesession: insert rotated refresh token: %w", err)
	}
	return id, nil
}

// OpenInput is what a new session needs besides the account.
type OpenInput struct {
	Now    time.Time
	Limits authsettings.Limits
	Device Device
}

// Open starts a device session for the account (SP-BR2, SP-BR7): a new family, its first refresh row, and its
// auth_sessions row. The absolute end is Now plus the absolute limit; the refresh token expires at the earlier of
// Now plus the idle limit and the absolute end. The caller holds the account lock and read row under it.
func (i Issuer) Open(ctx context.Context, d DBTX, row AccountRow, in OpenInput) (contract.AuthSession, error) {
	jti, familyID := platformauth.NewJTI(), platformauth.NewFamilyID()
	absoluteEnd := in.Now.Add(in.Limits.Absolute())
	refreshEnd := EarlierOf(in.Now.Add(in.Limits.Idle()), absoluteEnd)
	issuedAt, err := IssuedAt(ctx, d, row.ID, in.Now)
	if err != nil {
		return contract.AuthSession{}, err
	}
	if _, err := InsertRefreshToken(ctx, d, RefreshRow{JTI: jti, FamilyID: familyID, AccountID: row.ID, ExpiresAt: refreshEnd, Device: in.Device}); err != nil {
		return contract.AuthSession{}, err
	}
	err = store.New(d).InsertAuthSession(ctx, store.InsertAuthSessionParams{
		AccountID: row.ID, FamilyID: familyID, Now: tstz(in.Now), AbsoluteExpiresAt: tstz(absoluteEnd),
		DeviceLabel: Label(in.Device.UserAgent), UserAgent: db.TextOrNull(in.Device.UserAgent), Ip: db.TextOrNull(in.Device.IP),
	})
	if err != nil {
		return contract.AuthSession{}, fmt.Errorf("devicesession: insert session: %w", err)
	}
	return i.Issue(row, jti, familyID, Times{Now: in.Now, IssuedAt: issuedAt, RefreshExpiresAt: refreshEnd, AbsoluteEnd: absoluteEnd})
}

// EarlierOf returns the earlier of two instants.
func EarlierOf(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// EndAll ends every session of the account with one reason: it revokes every refresh row and marks every live
// auth_sessions row (SP-BR10, SP-BR11). Both writes belong to the caller's transaction, so the reason and the state
// cannot differ (data.md → Data rules). The caller holds the account lock.
func EndAll(ctx context.Context, d DBTX, accountID, reason string, now time.Time) error {
	q := store.New(d)
	if err := q.RevokeAccountRefreshTokens(ctx, store.RevokeAccountRefreshTokensParams{RevokedAt: UTC(now), AccountID: accountID}); err != nil {
		return fmt.Errorf("devicesession: revoke refresh tokens: %w", err)
	}
	if _, err := q.EndAccountAuthSessions(ctx, store.EndAccountAuthSessionsParams{
		EndedAt: tstz(now), EndReason: db.TextOrNull(reason), AccountID: accountID,
	}); err != nil {
		return fmt.Errorf("devicesession: end sessions: %w", err)
	}
	return nil
}

// EndOthers ends every session of the account except the one of keepFamilyID, with one reason, and revokes the refresh
// rows of the ended families (a self change of the username keeps the caller's session). The caller holds the account
// lock and the transaction.
func EndOthers(ctx context.Context, d DBTX, accountID, keepFamilyID, reason string, now time.Time) error {
	q := store.New(d)
	families, err := q.EndOtherAuthSessions(ctx, store.EndOtherAuthSessionsParams{
		EndedAt: tstz(now), EndReason: db.TextOrNull(reason), AccountID: accountID, KeepFamilyID: keepFamilyID,
	})
	if err != nil {
		return fmt.Errorf("devicesession: end other sessions: %w", err)
	}
	if len(families) == 0 {
		return nil
	}
	if err := q.RevokeRefreshFamilies(ctx, store.RevokeRefreshFamiliesParams{RevokedAt: UTC(now), AccountID: accountID, FamilyIds: families}); err != nil {
		return fmt.Errorf("devicesession: revoke other families: %w", err)
	}
	return nil
}

// Stamp writes the revocation time of the account from the Postgres clock (BR3). Every access token issued before it
// answers 401; the refresh rows stay (a role change, SP-BR12). It returns ErrNotFound for an unknown account.
func Stamp(ctx context.Context, d DBTX, accountID string) error {
	n, err := store.New(d).StampAccountRevocation(ctx, accountID)
	if err != nil {
		return fmt.Errorf("devicesession: stamp revocation: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
