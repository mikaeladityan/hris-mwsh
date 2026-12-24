package accountadmin_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
)

// T17 (auth AA-BR12, AA-AB11, AA-AC16): SetStatus voids the live account link with ACCOUNT_ENDED when the account
// becomes SUSPENDED. The employee resign path and the manager suspend of the User menu both call SetStatus, so one
// writer covers both. The deadline job uses LockForDeadline, which never voids.

var endLinkLifetimes = accountlink.Lifetimes{Activate: 7 * 24 * time.Hour, Reset: time.Hour}

// endLinkAccount makes an ACTIVE account with the flag (so the link purpose is ACTIVATE) and one live link for it.
func endLinkAccount(t *testing.T, pool *pgxpool.Pool, email string) (string, accountlink.Issued) {
	t.Helper()
	id := periodAccount(t, pool, email, accountadmin.StatusActive, true)
	var issued accountlink.Issued
	err := inTx(t, pool, func(tx pgx.Tx) (err error) {
		if err := accountadmin.LockSessions(context.Background(), tx, id); err != nil {
			return err
		}
		issued, err = accountlink.New().Issue(context.Background(), tx, accountlink.IssueInput{
			AccountID: id, IssuedByAccountID: "actor", IssuedByName: "HR Admin", Lifetimes: endLinkLifetimes,
		})
		return err
	})
	if err != nil {
		t.Fatalf("issue for %s: %v", id, err)
	}
	return id, issued
}

// linkVoid reads the void state of one link row.
func linkVoid(t *testing.T, pool *pgxpool.Pool, linkID string) (voided bool, reason string) {
	t.Helper()
	var at *time.Time
	var r *string
	err := pool.QueryRow(context.Background(), `SELECT voided_at, void_reason FROM account_links WHERE id = $1`, linkID).Scan(&at, &r)
	if err != nil {
		t.Fatal(err)
	}
	if r != nil {
		reason = *r
	}
	return at != nil, reason
}

func setStatusLocked(t *testing.T, pool *pgxpool.Pool, id string, status accountadmin.Status) error {
	t.Helper()
	return inTx(t, pool, func(tx pgx.Tx) error {
		if err := accountadmin.LockSessions(context.Background(), tx, id); err != nil {
			return err
		}
		return accountadmin.SetStatus(context.Background(), tx, id, status)
	})
}

func peekRefused(t *testing.T, pool *pgxpool.Pool, token string) bool {
	t.Helper()
	_, err := accountlink.New().Peek(context.Background(), pool, token)
	if err != nil && !errors.Is(err, accountlink.ErrNotRedeemable) {
		// s23-F1: a failed read is no refusal. A test that expects a refusal must not pass on a query error.
		t.Fatalf("peek failed with %v, want nil or ErrNotRedeemable", err)
	}
	return err != nil
}

// AA-AB11, AA-AC16: a manager suspend and a resign both reach SetStatus(SUSPENDED); the live link is voided
// with ACCOUNT_ENDED and the token is a dead token (the redeem route maps it to the uniform 404).
func TestT17_SetStatusSuspendedVoidsTheLiveLinkWithAccountEnded(t *testing.T) {
	pool := seed(t)
	id, issued := endLinkAccount(t, pool, "t17-suspend@example.test")
	if peekRefused(t, pool, issued.Token) {
		t.Fatal("the fresh link must be redeemable before the suspend")
	}

	if err := setStatusLocked(t, pool, id, accountadmin.StatusSuspended); err != nil {
		t.Fatalf("suspend: %v", err)
	}

	voided, reason := linkVoid(t, pool, issued.ID)
	if !voided || reason != string(accountlink.VoidAccountEnded) {
		t.Fatalf("link voided=%v reason=%q, want voided with ACCOUNT_ENDED", voided, reason)
	}
	if !peekRefused(t, pool, issued.Token) {
		t.Fatal("the voided token must be a dead token")
	}
}

// SetStatus ACTIVE (a re-enable, an employee start) voids nothing.
func TestT17_SetStatusActiveVoidsNothing(t *testing.T) {
	pool := seed(t)
	id, issued := endLinkAccount(t, pool, "t17-active@example.test")

	if err := setStatusLocked(t, pool, id, accountadmin.StatusActive); err != nil {
		t.Fatalf("set active: %v", err)
	}

	if voided, reason := linkVoid(t, pool, issued.ID); voided {
		t.Fatalf("link voided with %q on ACTIVE, want it live", reason)
	}
	if peekRefused(t, pool, issued.Token) {
		t.Fatal("the link must stay redeemable")
	}
}

// The deadline job suspends through LockForDeadline. It leaves the link row as it is: the redeem refuses it only
// because the account is SUSPENDED (AA-BR12), so a re-enable by HR keeps the same link.
func TestT17_LockForDeadlineDoesNotVoidTheLink(t *testing.T) {
	pool := seed(t)
	id, issued := endLinkAccount(t, pool, "t17-deadline@example.test")

	var locked bool
	err := inTx(t, pool, func(tx pgx.Tx) (err error) {
		if err := accountadmin.LockSessions(context.Background(), tx, id); err != nil {
			return err
		}
		locked, err = accountadmin.LockForDeadline(context.Background(), tx, id, time.Now().Add(time.Hour))
		return err
	})
	if err != nil {
		t.Fatalf("lock for deadline: %v", err)
	}
	if !locked {
		t.Fatal("the account must be locked: its period is before the cutoff")
	}

	if voided, reason := linkVoid(t, pool, issued.ID); voided {
		t.Fatalf("link voided with %q by the deadline job, want it untouched", reason)
	}
}

// Only a live link is voided: a link that is already voided or used keeps its reason.
func TestT17_SuspendKeepsTheReasonOfAnEarlierVoid(t *testing.T) {
	pool := seed(t)
	id, issued := endLinkAccount(t, pool, "t17-earlier@example.test")
	err := inTx(t, pool, func(tx pgx.Tx) error {
		if err := accountadmin.LockSessions(context.Background(), tx, id); err != nil {
			return err
		}
		return accountlink.New().Void(context.Background(), tx, id, issued.ID)
	})
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}

	if err := setStatusLocked(t, pool, id, accountadmin.StatusSuspended); err != nil {
		t.Fatalf("suspend: %v", err)
	}

	if _, reason := linkVoid(t, pool, issued.ID); reason != string(accountlink.VoidCancelled) {
		t.Fatalf("reason %q, want CANCELLED kept", reason)
	}
}

// An account with no link, and an unknown account, keep their old answers.
func TestT17_SuspendWithNoLinkAndAnUnknownAccount(t *testing.T) {
	pool := seed(t)

	if err := setStatusLocked(t, pool, "target", accountadmin.StatusSuspended); err != nil {
		t.Fatalf("suspend with no link: %v", err)
	}
	err := setStatusLocked(t, pool, "missing", accountadmin.StatusSuspended)
	if !errors.Is(err, accountadmin.ErrNotFound) {
		t.Fatalf("unknown account: got %v, want ErrNotFound", err)
	}
}
