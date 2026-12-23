package accountadmin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// The change of a username (employee BR59). SetUsername is the one writer: the self-service route of `me` and the
// HR route of `user` both call it.

// CodeUsernameTaken and CodeUsernameChangeTooSoon are the 409 codes of the contract (error codes of N5).
const (
	CodeUsernameTaken         = "USERNAME_TAKEN"
	CodeUsernameChangeTooSoon = "USERNAME_CHANGE_TOO_SOON"
)

// ErrSelfChangeNeedsSession means that a self change came without the session family or the operation time. Nothing is
// written. The caller maps it to an answer (the token has no session: sign in again).
var ErrSelfChangeNeedsSession = errors.New("accountadmin: a self username change needs the session family and the time")

// SetUsernameInput is one change of a username.
type SetUsernameInput struct {
	AccountID string
	// Username is the typed value. SetUsername trims and lower-cases it (BR59 item 3).
	Username string
	// Self marks the change of the owner. It checks the interval and moves username_changed_at; an HR change does
	// neither (BR59 items 1 and 2).
	Self bool
	// IntervalDays is the Settings parameter employee.username.self_change_interval_days. 0 turns the limit off.
	// Used only when Self is true.
	IntervalDays int
	// KeepFamilyID is the refresh token family of the session that made a self change; the change keeps it and ends
	// every other session. An HR change ends every session of the account.
	KeepFamilyID string
	// Now is the time of the operation, from the service. A self change ends the other sessions at this time. It is
	// required when Self is true.
	Now time.Time
}

// SetUsernameResult tells what the change did.
type SetUsernameResult struct {
	// Username is the active username after the call.
	Username string
	// Changed is false when the value equals the current one (200 and no change, BR59 item 3).
	Changed bool
}

func invalidUsername(message string) *httpx.AppError {
	return httpx.Validation("Validasi gagal", []httpx.Issue{{Code: "invalid_value", Path: []any{"username"}, Message: message}})
}

// HasGeneratedNumberShape reports whether value is a company code, then 8 digits that form a real date, then 1 to 9
// digits: the shape of a generated employee number (employee BR42 item 3). The codes are the codes of every company.
func HasGeneratedNumberShape(value string, codes []string) bool {
	value = strings.ToUpper(value)
	for _, code := range codes {
		rest, found := strings.CutPrefix(value, strings.ToUpper(code))
		if !found || len(rest) < 9 || len(rest) > 17 || strings.Trim(rest, "0123456789") != "" {
			continue
		}
		if _, err := time.Parse("20060102", rest[:8]); err == nil {
			return true
		}
	}
	return false
}

// SetUsername changes the active username of an account (BR59). The caller opens the transaction (db.InTx) and
// writes the activity line after the call; any error means the caller rolls back, so a refused change leaves no
// partial write. Steps: the format and the shape (422), the account session lock (D14), the same-value check, the
// interval as one conditional update for a self change (D12), the old row retired, the new row inserted (the
// primary key is the guard: 409 USERNAME_TAKEN, a retired name included), and the sessions ended.
// An account with no active username gets its first one here (no row to retire, d11b-F1).
// It returns ErrNotFound for an unknown account.
func SetUsername(ctx context.Context, d DBTX, in SetUsernameInput) (SetUsernameResult, error) {
	queries := store.New(d)
	name := LoginIdentifier(KindUsername, in.Username)
	if !usernameShape.MatchString(name) {
		return SetUsernameResult{}, invalidUsername("Username harus 3 huruf a sampai z")
	}
	// A self change keeps the session of the caller, so it needs the family of that session and the time of the
	// operation. Without them it fails closed before any write: it must never end the caller's own session.
	if in.Self && (in.KeepFamilyID == "" || in.Now.IsZero()) {
		return SetUsernameResult{}, ErrSelfChangeNeedsSession
	}

	if err := LockSessions(ctx, d, in.AccountID); err != nil {
		return SetUsernameResult{}, err
	}
	current, err := queries.GetActiveUsername(ctx, in.AccountID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return SetUsernameResult{}, fmt.Errorf("accountadmin: read the active username: %w", err)
	}
	if err == nil && current == name {
		return SetUsernameResult{Username: name}, nil
	}

	if in.Self {
		n, err := queries.StampUsernameSelfChange(ctx, store.StampUsernameSelfChangeParams{ID: in.AccountID, IntervalDays: int32(in.IntervalDays)}) //nolint:gosec // 0 to 365
		if err != nil {
			return SetUsernameResult{}, fmt.Errorf("accountadmin: stamp the username change: %w", err)
		}
		if n == 0 {
			return SetUsernameResult{}, tooSoon(ctx, queries, in)
		}
	}
	if _, err := queries.RetireUsernameIdentifier(ctx, in.AccountID); err != nil {
		return SetUsernameResult{}, fmt.Errorf("accountadmin: retire the username: %w", err)
	}
	inserted, err := queries.InsertUsernameIdentifier(ctx, store.InsertUsernameIdentifierParams{Identifier: name, AccountID: in.AccountID})
	if err != nil {
		return SetUsernameResult{}, fmt.Errorf("accountadmin: insert the username: %w", err)
	}
	if inserted == 0 {
		return SetUsernameResult{}, httpx.Conflict("Username sudah digunakan", CodeUsernameTaken, nil)
	}

	if in.Self {
		if err := devicesession.EndOthers(ctx, d, in.AccountID, in.KeepFamilyID, devicesession.ReasonRemote, in.Now); err != nil {
			return SetUsernameResult{}, fmt.Errorf("accountadmin: end the other sessions: %w", err)
		}
	} else if err := RevokeSessions(ctx, d, in.AccountID); err != nil {
		return SetUsernameResult{}, err
	}
	return SetUsernameResult{Username: name, Changed: true}, nil
}

// tooSoon builds the 409 of a self change inside the interval, or ErrNotFound when the account is unknown.
func tooSoon(ctx context.Context, queries *store.Queries, in SetUsernameInput) error {
	changedAt, err := queries.GetUsernameChangedAt(ctx, in.AccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("accountadmin: read the username change time: %w", err)
	}
	next := NextUsernameChange(changedAt.Time, in.IntervalDays)
	return httpx.Conflict("Username baru dapat diganti lagi setelah jeda berakhir", CodeUsernameChangeTooSoon,
		map[string]any{"next_allowed_at": jsontime.Format(next)})
}

// NextUsernameChange is the time from which an account may change its own username again.
func NextUsernameChange(changedAt time.Time, intervalDays int) time.Time {
	return changedAt.AddDate(0, 0, intervalDays)
}
