// Package accountlink is the one writer of the table `account_links` (docs/modules/auth/data.md → Account links).
// The employee, user, auth, and me modules call it, so none of them imports another module (A02, A08).
//
// The caller owns the transaction and the account session lock: this package never opens a transaction and never takes
// the lock (D14; accountadmin imports this package, so this package cannot import accountadmin). Take
// `accountadmin.LockSessions` first, then call Issue, Void, VoidLive, or Redeem. The check functions return
// *httpx.AppError for a refusal; the caller rolls back on any error.
//
// The clock. Every decision under the lock reads `clock_timestamp()` inside its own statement, never `now()`, because
// `now()` is the start of the transaction and a wait for the lock moves the decision past it (data.md → Clock). Only the
// state read uses `now()`. A Links value built by NewWithFixedClock gives a fixed time to every statement: for tests only.
package accountlink

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// DBTX is a pool or a transaction.
type DBTX = store.DBTX

// Purpose of a link. ACTIVATE while the account flag `must_change_password` is on at issue time, else RESET (AA-BR3).
type Purpose string

const (
	PurposeActivate Purpose = "ACTIVATE"
	PurposeReset    Purpose = "RESET"
)

// VoidReason is the reason of a void. The values equal the CHECK of the table.
type VoidReason string

const (
	// VoidReplaced: a new link replaced this one, or the issue voided an expired unused row.
	VoidReplaced VoidReason = "REPLACED"
	// VoidCancelled: a person with the right voided the link.
	VoidCancelled VoidReason = "CANCELLED"
	// VoidAccountEnded: a manager suspended the account or the employee resigned.
	VoidAccountEnded VoidReason = "ACCOUNT_ENDED"
	// VoidPasswordSet: the owner set a first password through `/me/password`.
	VoidPasswordSet VoidReason = "PASSWORD_SET"
)

// The 409 codes of the issue and void routes.
const (
	CodeLinkAlreadyLive = "LINK_ALREADY_LIVE"
	CodeLinkChanged     = "LINK_CHANGED"
	CodeLinkNotLive     = "LINK_NOT_LIVE"
)

var (
	// ErrAccountNotFound means that Issue found no account with the id.
	ErrAccountNotFound = errors.New("accountlink: account not found")
	// ErrNotRedeemable is the one answer for every dead token: unknown, malformed, used, expired, voided, a suspended
	// account, or a purpose that does not match the flag. The caller maps it to the uniform 404 (AA-BR6).
	ErrNotRedeemable = errors.New("accountlink: link is not redeemable")
)

const pgUniqueViolation = "23505"

// Links is the writer. The zero value is not valid: use New.
type Links struct {
	at pgtype.Timestamptz // invalid (NULL) in production: each statement reads clock_timestamp()
}

// New returns the production writer: every decision reads the Postgres clock inside its statement.
func New() *Links { return &Links{} }

// NewWithFixedClock returns a writer whose statements all use `at`. It is for tests of the boundary
// `expires_at - 1 ms` and `expires_at` (AA-AC7). Production code never calls it.
func NewWithFixedClock(at time.Time) *Links {
	return &Links{at: pgtype.Timestamptz{Time: at, Valid: true}}
}

// Lifetimes are the two lifetimes in force (the Settings keys `auth.link.activate_days` and `auth.link.reset_minutes`,
// read by authsettings.ReadLinkSettings). They are fixed on the row at issue time (AA-BR4).
type Lifetimes struct {
	Activate time.Duration
	Reset    time.Duration
}

// IssueInput is one issue. IssuedByName is the fallback for the snapshot of the actor name: the insert stores the name
// of the actor profile when it has one. The snapshot stays when the actor account is deleted.
type IssueInput struct {
	AccountID string
	// ReplaceLinkID is the id of the live link that the caller saw in a confirm and approved, or "" for none.
	ReplaceLinkID     string
	IssuedByAccountID string
	IssuedByName      string
	Lifetimes         Lifetimes
}

// Issued is a made link. Token is the plain text, shown once to the caller and stored nowhere.
type Issued struct {
	ID        string
	Token     string
	Purpose   Purpose
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Issue makes a link under the account lock that the caller holds. In order:
//  1. it voids every unused, unvoided row past its expiry (REPLACED), also with no replace id: an expired row is no live link.
//     When the live read then finds no row, it voids again, because a row can expire between the two statements;
//  2. a live link plus no replace id gives 409 LINK_ALREADY_LIVE; a live link with another id, or a replace id with no
//     live link, gives 409 LINK_CHANGED (the caller saw an old state); a live link with the same id is voided (REPLACED);
//  3. it inserts the new row.
//
// The unique violation of the one-live-link index is mapped too, so a caller that forgot the lock gets a 409 and no 500 (D03).
func (l *Links) Issue(ctx context.Context, d DBTX, in IssueInput) (Issued, error) {
	q := store.New(d)
	if _, err := q.VoidExpiredUnused(ctx, store.VoidExpiredUnusedParams{AccountID: in.AccountID, At: l.at}); err != nil {
		return Issued{}, fmt.Errorf("accountlink: void expired: %w", err)
	}
	live, err := q.GetLiveLink(ctx, store.GetLiveLinkParams{AccountID: in.AccountID, At: l.at})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// A row can pass its expiry between the first void and this read. The Postgres clock moves on, and the old row
		// is still in the one-live-link index. A second void, with a later clock, takes every row that this read did
		// not count as live, so the insert cannot hit the index (D03, AA-AC36).
		if _, err := q.VoidExpiredUnused(ctx, store.VoidExpiredUnusedParams{AccountID: in.AccountID, At: l.at}); err != nil {
			return Issued{}, fmt.Errorf("accountlink: void expired again: %w", err)
		}
		if in.ReplaceLinkID != "" {
			return Issued{}, changed()
		}
	case err != nil:
		return Issued{}, fmt.Errorf("accountlink: read live link: %w", err)
	case in.ReplaceLinkID == "":
		return Issued{}, httpx.Conflict("The account already has a live link", CodeLinkAlreadyLive, nil)
	case in.ReplaceLinkID != live.ID:
		return Issued{}, changed()
	default:
		if _, err := q.VoidLinkByID(ctx, store.VoidLinkByIDParams{ID: live.ID, Reason: string(VoidReplaced), At: l.at}); err != nil {
			return Issued{}, fmt.Errorf("accountlink: void replaced link: %w", err)
		}
	}

	token, hash, err := NewToken()
	if err != nil {
		return Issued{}, err
	}
	row, err := q.InsertLink(ctx, store.InsertLinkParams{
		AccountID:         in.AccountID,
		TokenHash:         hash,
		ActivateSeconds:   in.Lifetimes.Activate.Seconds(),
		ResetSeconds:      in.Lifetimes.Reset.Seconds(),
		IssuedByAccountID: pgtype.Text{String: in.IssuedByAccountID, Valid: in.IssuedByAccountID != ""},
		IssuedByName:      in.IssuedByName,
		At:                l.at,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Issued{}, ErrAccountNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		return Issued{}, httpx.Conflict("The account already has a live link", CodeLinkAlreadyLive, nil)
	}
	if err != nil {
		return Issued{}, fmt.Errorf("accountlink: insert link: %w", err)
	}
	return Issued{
		ID: row.ID, Token: token, Purpose: Purpose(row.Purpose),
		CreatedAt: row.CreatedAt.Time, ExpiresAt: row.ExpiresAt.Time,
	}, nil
}

func changed() *httpx.AppError {
	return httpx.Conflict("The link changed. Read the state again.", CodeLinkChanged, nil)
}

// Void cancels the live link that the caller confirmed (`link_id`), under the account lock. No live link (never made,
// used, voided, or expired) gives 409 LINK_NOT_LIVE; a live link with another id gives 409 LINK_CHANGED. Both change nothing.
func (l *Links) Void(ctx context.Context, d DBTX, accountID, linkID string) error {
	q := store.New(d)
	live, err := q.GetLiveLink(ctx, store.GetLiveLinkParams{AccountID: accountID, At: l.at})
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.Conflict("The account has no live link", CodeLinkNotLive, nil)
	}
	if err != nil {
		return fmt.Errorf("accountlink: read live link: %w", err)
	}
	if live.ID != linkID {
		return changed()
	}
	if _, err := q.VoidLinkByID(ctx, store.VoidLinkByIDParams{ID: live.ID, Reason: string(VoidCancelled), At: l.at}); err != nil {
		return fmt.Errorf("accountlink: void link: %w", err)
	}
	return nil
}

// VoidLive is the system void (PASSWORD_SET, ACCOUNT_ENDED), under the account lock. It voids the live link of the account,
// of one purpose or, with an empty purpose, of both, and answers how many rows it voided (0 or 1). An expired row stays as it is.
func (l *Links) VoidLive(ctx context.Context, d DBTX, accountID string, reason VoidReason, purpose Purpose) (int64, error) {
	n, err := store.New(d).VoidLiveLinks(ctx, store.VoidLiveLinksParams{
		AccountID: accountID, Reason: string(reason), At: l.at,
		Purpose: pgtype.Text{String: string(purpose), Valid: purpose != ""},
	})
	if err != nil {
		return 0, fmt.Errorf("accountlink: void live link: %w", err)
	}
	return n, nil
}

// Redeemable is a link that passed the unlocked pre-read or the atomic mark.
type Redeemable struct {
	ID        string
	AccountID string
	Purpose   Purpose
	// ExpiresAt is the expiry fixed on the row. The redeem audit line holds it (AA-AC17).
	ExpiresAt time.Time
}

// Peek is the unlocked pre-read of the redeem: one indexed read, no password hash. It carries the same predicates as
// Redeem (live, account not SUSPENDED, purpose matches the flag), so a dead token answers before the password policy runs
// and a weak password cannot show that a link is live. ErrNotRedeemable for every dead case. The result is a hint:
// Redeem decides.
func (l *Links) Peek(ctx context.Context, d DBTX, token string) (Redeemable, error) {
	hash, ok := HashToken(token)
	if !ok {
		return Redeemable{}, ErrNotRedeemable
	}
	row, err := store.New(d).PeekRedeemable(ctx, store.PeekRedeemableParams{TokenHash: hash, At: l.at})
	if errors.Is(err, pgx.ErrNoRows) {
		return Redeemable{}, ErrNotRedeemable
	}
	if err != nil {
		return Redeemable{}, fmt.Errorf("accountlink: peek: %w", err)
	}
	return Redeemable{ID: row.ID, AccountID: row.AccountID, Purpose: Purpose(row.Purpose), ExpiresAt: row.ExpiresAt.Time}, nil
}

// Redeem marks the link used in one statement (D03), under the account lock that the caller holds. The statement is the
// decision: it checks live, expiry (exclusive: `expires_at <= clock` is expired), the account status, and the purpose
// against the flag, with `clock_timestamp()` read after the lock wait (AA-AC7, AA-AC34). ErrNotRedeemable when no row matches.
// The password write and the rest of AA-BR7 follow in the caller's transaction; a rollback undoes the mark with them.
func (l *Links) Redeem(ctx context.Context, d DBTX, token string) (Redeemable, error) {
	hash, ok := HashToken(token)
	if !ok {
		return Redeemable{}, ErrNotRedeemable
	}
	row, err := store.New(d).MarkLinkUsed(ctx, store.MarkLinkUsedParams{TokenHash: hash, At: l.at})
	if errors.Is(err, pgx.ErrNoRows) {
		return Redeemable{}, ErrNotRedeemable
	}
	if err != nil {
		return Redeemable{}, fmt.Errorf("accountlink: mark used: %w", err)
	}
	return Redeemable{ID: row.ID, AccountID: row.AccountID, Purpose: Purpose(row.Purpose), ExpiresAt: row.ExpiresAt.Time}, nil
}

// State is the link state of an account (AA-BR18).
type State string

const (
	StateNone    State = "NONE"
	StateLive    State = "LIVE"
	StateExpired State = "EXPIRED"
)

// LinkState is the answer of the state read. LinkID, Purpose, and ExpiresAt are set for LIVE; Purpose and
// ExpiresAt are also set for EXPIRED. They are zero for NONE.
type LinkState struct {
	State     State
	LinkID    string
	Purpose   Purpose
	ExpiresAt time.Time
}

// ReadState reads the state from the latest row of the account by `created_at`. It takes no lock and reads `now()`: one
// statement, one clock. No row, or a used or voided latest row: NONE.
func ReadState(ctx context.Context, d DBTX, accountID string) (LinkState, error) {
	row, err := store.New(d).GetLinkState(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return LinkState{State: StateNone}, nil
	}
	if err != nil {
		return LinkState{}, fmt.Errorf("accountlink: read state: %w", err)
	}
	if State(row.State) == StateNone {
		return LinkState{State: StateNone}, nil
	}
	out := LinkState{State: State(row.State), Purpose: Purpose(row.Purpose), ExpiresAt: row.ExpiresAt.Time}
	if out.State == StateLive {
		out.LinkID = row.ID
	}
	return out, nil
}
