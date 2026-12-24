package user

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// codeAccountSuspended is the 409 of an issue to a suspended account (AA-BR10).
const codeAccountSuspended = "ACCOUNT_SUSPENDED"

// linkService issues and voids the account link of an account with no employee (UA-BR2). It keeps the dependencies of
// the link routes; the rest of the module stays function based.
type linkService struct {
	pool     *pgxpool.Pool
	activity *activity.Writer
	links    *accountlink.Links
	// limiter counts the issue and void calls of an actor in Redis (AA-BR6). A nil limiter fails closed with a 503.
	limiter *accountlink.Limiter
	reader  *settings.Reader
	// pusher adds a push job to the notice of a RESET link. A nil pusher writes the notice row only.
	pusher *notify.Pusher
	now    func() time.Time
}

func (s *linkService) clock() time.Time {
	if s.now == nil {
		return time.Now()
	}
	return s.now()
}

// count counts one issue or void call of the actor before the transaction. A 429 or a 503 makes no link (AA-BR6).
func (s *linkService) count(ctx context.Context, actorID string) error {
	if s.limiter == nil {
		return httpx.ServiceUnavailable("Service temporarily unavailable", accountlink.CodeUnavailable, 5)
	}
	return s.limiter.Issue(ctx, actorID)
}

// lockTarget takes the account session lock (step 4 of D14), then RBAC_GRANT, and reads every fact again under both:
// the scope of the actor, the employee owner, the protection of the target, and the keys of the actor (UA-BR5, UA-BR8).
// A check before the lock is only an early refusal. RBAC_GRANT serializes this check with a change of the Role keys of
// the actor or the target. It stays held until the transaction ends.
// The order of the answers: own account 403, scope or unknown id 404 (one body), employee-owned 409, protected target
// or a key the actor lacks 403.
func (s *linkService) lockTarget(ctx context.Context, tx pgx.Tx, actor auth.User, id string) (store.GetAccountAccessRow, error) {
	if actor.ID != "" && id == actor.ID {
		return store.GetAccountAccessRow{}, errSelfManage()
	}
	if err := accountadmin.LockSessions(ctx, tx, id); err != nil {
		return store.GetAccountAccessRow{}, err
	}
	if err := accountadmin.LockRbacGrant(ctx, tx); err != nil {
		return store.GetAccountAccessRow{}, err
	}
	// The decision: the account row is locked and the scope is read after the wait for the locks (D03).
	if err := recheckScopeLocked(ctx, tx, actor, id); err != nil {
		return store.GetAccountAccessRow{}, err
	}
	queries := store.New(tx)
	if err := assertNotEmployeeAccount(ctx, queries, id); err != nil {
		return store.GetAccountAccessRow{}, err
	}
	row, err := queries.GetAccountAccess(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.GetAccountAccessRow{}, errUserNotFound()
	}
	if err != nil {
		return store.GetAccountAccessRow{}, fmt.Errorf("user: read account: %w", err)
	}
	if rbac.IsProtectedRole(row.RoleSlug, row.PositionIsSystem) {
		return store.GetAccountAccessRow{}, errProtectedTarget()
	}
	if err := assertTargetKeysHeld(ctx, queries, actor.ID, row.Permissions); err != nil {
		return store.GetAccountAccessRow{}, err
	}
	return row, nil
}

// issue makes the link of an account, or replaces the live link that the caller confirmed with `replaceLinkID`
// (UA-BR2, auth AA-BR3, AA-BR5). The purpose comes from the flag of the account. The plain token is in the answer
// once. One audit row per company of the account access list, all with the same link id; a RESET link also sends one
// notice to the owner (AA-BR11).
func (s *linkService) issue(ctx context.Context, actor auth.User, id, replaceLinkID string) (contract.ResponseAccountLinkIssued, error) {
	if err := s.count(ctx, actor.ID); err != nil {
		return contract.ResponseAccountLinkIssued{}, err
	}
	var out contract.ResponseAccountLinkIssued
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		target, err := s.lockTarget(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if target.Status == store.STATUSSUSPENDED {
			return httpx.Conflict("Akun dinonaktifkan, aktifkan kembali sebelum membuat tautan", codeAccountSuspended, nil)
		}
		link, err := authsettings.ReadLinkSettings(ctx, s.reader, tx, s.clock())
		if err != nil {
			return err
		}
		issued, err := s.links.Issue(ctx, tx, accountlink.IssueInput{
			AccountID: id, ReplaceLinkID: replaceLinkID, IssuedByAccountID: actor.ID, IssuedByName: actor.Email,
			Lifetimes: accountlink.Lifetimes{Activate: link.Activate(), Reset: link.Reset()},
		})
		if errors.Is(err, accountlink.ErrAccountNotFound) {
			return errUserNotFound()
		}
		if err != nil {
			return err
		}
		// The audit line holds the ids and the expiry, never the token or the email.
		description := fmt.Sprintf("Account link %s issued for user %s (link %s, expires %s)",
			issued.Purpose, id, issued.ID, issued.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z"))
		if err := logAccountTx(ctx, tx, s.activity, id, activity.Create, description); err != nil {
			return err
		}
		if issued.Purpose == accountlink.PurposeReset {
			if err := s.pusher.InsertAndPush(ctx, tx, s.clock(), []string{id},
				"Tautan reset kata sandi dibuat",
				"Administrator membuat tautan reset untuk akun Anda. Kata sandi lama tetap berlaku sampai tautan dipakai.", ""); err != nil {
				return err
			}
		}
		whatsapp, err := s.whatsapp(ctx, tx, id, link)
		if err != nil {
			return err
		}
		out = contract.ResponseAccountLinkIssued{
			Token: issued.Token, Purpose: contract.AccountLinkPurpose(issued.Purpose),
			ExpiresAt: jsontime.Time(issued.ExpiresAt), WhatsappNumber: whatsapp,
		}
		return nil
	})
	if err != nil {
		return contract.ResponseAccountLinkIssued{}, err
	}
	return out, nil
}

// whatsapp is the digits of `users.phone` for a `wa.me` link, or nil when the phone gives no number (UA-BR4).
func (s *linkService) whatsapp(ctx context.Context, tx pgx.Tx, id string, link authsettings.LinkSettings) (*string, error) {
	phone, err := store.New(tx).GetUserPhone(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("user: read phone: %w", err)
	}
	number := accountlink.WhatsAppNumber(phone.String, link.DefaultCountryCode)
	if number == "" {
		return nil, nil
	}
	return &number, nil
}

// void cancels the live link that the caller confirmed with `linkID` (AA-AC39). No live link gives 409 LINK_NOT_LIVE; a
// live link with another id gives 409 LINK_CHANGED. Both change nothing. The scope is read again under the lock.
func (s *linkService) void(ctx context.Context, actor auth.User, id, linkID string) error {
	if linkID == "" {
		return errValidation("invalid_value", "link_id wajib diisi", "link_id")
	}
	if err := s.count(ctx, actor.ID); err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockTarget(ctx, tx, actor, id); err != nil {
			return err
		}
		// The audit line holds the purpose and the expiry of the link that is voided (AA-AC17).
		state, err := accountlink.ReadState(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.links.Void(ctx, tx, id, linkID); err != nil {
			return err
		}
		description := fmt.Sprintf("Account link voided for user %s (link %s)", id, linkID)
		if state.State == accountlink.StateLive && state.LinkID == linkID {
			description = fmt.Sprintf("Account link %s voided for user %s (link %s, expires %s)",
				state.Purpose, id, linkID, state.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z"))
		}
		return logAccountTx(ctx, tx, s.activity, id, activity.Delete, description)
	})
}
