package employee

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The 409 codes of an issue to a target that cannot get a link (AA-BR10, AA-AC16).
const (
	codeAccountSuspended = "ACCOUNT_SUSPENDED"
	codeEmployeeInactive = "EMPLOYEE_INACTIVE"
	codeResignDateSet    = "RESIGN_DATE_SET"
	noAccountMessage     = "Akun karyawan tidak ditemukan"
	ownAccountMessage    = "Anda tidak dapat membuat tautan untuk akun Anda sendiri"
)

// linkTarget is the employee and the account of a link call, read after both locks.
type linkTarget struct {
	employee store.LockEmployeeForLinkRow
	account  string
}

// countLink counts one issue or void call of the actor before the transaction. A 429 or a 503 makes no link (AA-BR6).
// A service with no limiter fails closed.
func (s *Service) countLink(ctx context.Context, actorID string) error {
	if s.limiter == nil {
		return httpx.ServiceUnavailable("Service temporarily unavailable", accountlink.CodeUnavailable, 5)
	}
	return s.limiter.Issue(ctx, actorID)
}

// lockLinkTarget takes the two locks in the order of D14 (the employee row at step 3, then the account session lock at
// step 4) and reads every fact again under them: the company scope of the actor, the own account, and the account the
// employee holds (AA-BR10, AA-AC35). A check before the second lock is only an early refusal. The error answers: scope
// miss or unknown id 404 with one body, own account 403, no account 404.
func (s *Service) lockLinkTarget(ctx context.Context, tx pgx.Tx, q *store.Queries, id string) (linkTarget, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return linkTarget{}, err
	}
	locked, err := q.LockEmployeeForLink(ctx, id) // step 3
	if errors.Is(err, pgx.ErrNoRows) {
		return linkTarget{}, notFound(employeeNotFound)
	}
	if err != nil {
		return linkTarget{}, fmt.Errorf("employee: lock employee: %w", err)
	}
	if err := s.checkLinkScope(ctx, tx, user, locked.CompanyID); err != nil { // early refusal
		return linkTarget{}, err
	}
	if !locked.AccountID.Valid {
		return linkTarget{}, notFound(noAccountMessage)
	}
	account := locked.AccountID.String
	if err := accountadmin.LockSessions(ctx, tx, account); err != nil { // step 4
		return linkTarget{}, err
	}
	// The decision: the scope is read again after the wait for the locks.
	if err := s.checkLinkScope(ctx, tx, user, locked.CompanyID); err != nil {
		return linkTarget{}, err
	}
	if account == user.ID {
		return linkTarget{}, httpx.Forbidden(ownAccountMessage, "")
	}
	return linkTarget{employee: locked, account: account}, nil
}

func (s *Service) checkLinkScope(ctx context.Context, tx pgx.Tx, user auth.User, companyID string) error {
	scope, err := rbac.CompanyScope(ctx, tx, user)
	if err != nil {
		return err
	}
	if !scope.Allows(companyID) {
		return notFound(employeeNotFound)
	}
	return nil
}

// checkLinkEligible answers the 409 of a target that gets no link: a resign date, an inactive employee, or a suspended
// account (AA-BR10; the order of flow.md → Bulk run).
func checkLinkEligible(ctx context.Context, q *store.Queries, t linkTarget) error {
	if t.employee.ResignDate.Valid {
		return httpx.Conflict("Tanggal keluar karyawan sudah terisi, tautan tidak dapat dibuat", codeResignDateSet, nil)
	}
	if t.employee.Status == store.EmployeeStatusINACTIVE {
		return httpx.Conflict("Karyawan tidak aktif, tautan tidak dapat dibuat", codeEmployeeInactive, nil)
	}
	account, err := q.GetAccountForLink(ctx, t.account)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound(noAccountMessage)
	}
	if err != nil {
		return fmt.Errorf("employee: read account: %w", err)
	}
	if account.Status == store.STATUSSUSPENDED {
		return httpx.Conflict("Akun karyawan dinonaktifkan, aktifkan kembali sebelum membuat tautan", codeAccountSuspended, nil)
	}
	return nil
}

// IssueAccountLink makes the link of an employee account, or replaces the live link that the caller confirmed with
// `replaceLinkID` (AA-BR3, AA-BR5, AA-BR10). The purpose comes from the flag of the account, never from the caller. The
// plain token is in the answer once. One audit row per company of the account access list, all with the same link id;
// a RESET link also sends one notice to the owner (AA-BR11).
func (s *Service) IssueAccountLink(ctx context.Context, id, replaceLinkID string) (contract.ResponseAccountLinkIssued, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseAccountLinkIssued{}, err
	}
	if err := s.countLink(ctx, user.ID); err != nil {
		return contract.ResponseAccountLinkIssued{}, err
	}
	var out contract.ResponseAccountLinkIssued
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		target, err := s.lockLinkTarget(ctx, tx, q, id)
		if err != nil {
			return err
		}
		if err := checkLinkEligible(ctx, q, target); err != nil {
			return err
		}
		issued, link, err := s.issueLink(ctx, tx, q, user, target, replaceLinkID)
		if err != nil {
			return err
		}
		out = contract.ResponseAccountLinkIssued{
			Token: issued.Token, Purpose: contract.AccountLinkPurpose(issued.Purpose),
			ExpiresAt: jsontime.Time(issued.ExpiresAt), WhatsappNumber: whatsappOf(target.employee, link),
		}
		return nil
	})
	if err != nil {
		return contract.ResponseAccountLinkIssued{}, err
	}
	return out, nil
}

// issueLink makes the link under both locks of the target and writes its audit rows and, for a RESET link, the notice.
// The single issue and every item of the bulk run share it (AA-BR3, AA-BR11).
func (s *Service) issueLink(ctx context.Context, tx pgx.Tx, q *store.Queries, user auth.User, target linkTarget, replaceLinkID string,
) (accountlink.Issued, authsettings.LinkSettings, error) {
	link, err := s.readLinkSettings(ctx, tx)
	if err != nil {
		return accountlink.Issued{}, link, err
	}
	issued, err := s.links.Issue(ctx, tx, accountlink.IssueInput{
		AccountID: target.account, ReplaceLinkID: replaceLinkID,
		IssuedByAccountID: user.ID, IssuedByName: user.Email,
		Lifetimes: accountlink.Lifetimes{Activate: link.Activate(), Reset: link.Reset()},
	})
	if errors.Is(err, accountlink.ErrAccountNotFound) {
		return accountlink.Issued{}, link, notFound(noAccountMessage)
	}
	if err != nil {
		return accountlink.Issued{}, link, err
	}
	description := fmt.Sprintf("Account link %s issued for employee %s (link %s, account %s, expires %s)",
		issued.Purpose, target.employee.EmployeeNumber, issued.ID, target.account, issued.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z"))
	if err := s.logLinkEvent(ctx, tx, q, target.account, activity.Create, description); err != nil {
		return accountlink.Issued{}, link, err
	}
	if issued.Purpose == accountlink.PurposeReset {
		if err := s.pusher.InsertAndPush(ctx, tx, s.now(), []string{target.account},
			"Tautan reset kata sandi dibuat",
			"HR membuat tautan reset untuk akun Anda. Kata sandi lama tetap berlaku sampai tautan dipakai.", ""); err != nil {
			return accountlink.Issued{}, link, err
		}
	}
	return issued, link, nil
}

// VoidAccountLink cancels the live link that HR confirmed with `linkID` (AA-AC39). No live link gives 409 LINK_NOT_LIVE;
// a live link with another id gives 409 LINK_CHANGED. Both change nothing. The scope is read again under both locks.
func (s *Service) VoidAccountLink(ctx context.Context, id, linkID string) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	if linkID == "" {
		return invalid("invalid_value", "link_id wajib diisi", "link_id")
	}
	if err := s.countLink(ctx, user.ID); err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		target, err := s.lockLinkTarget(ctx, tx, q, id)
		if err != nil {
			return err
		}
		// The audit line holds the purpose and the expiry of the link that is voided (AA-AC17).
		state, err := accountlink.ReadState(ctx, tx, target.account)
		if err != nil {
			return err
		}
		if err := s.links.Void(ctx, tx, target.account, linkID); err != nil {
			return err
		}
		description := fmt.Sprintf("Account link voided for employee %s (link %s, account %s)",
			target.employee.EmployeeNumber, linkID, target.account)
		if state.State == accountlink.StateLive && state.LinkID == linkID {
			description = fmt.Sprintf("Account link %s voided for employee %s (link %s, account %s, expires %s)",
				state.Purpose, target.employee.EmployeeNumber, linkID, target.account, state.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z"))
		}
		return s.logLinkEvent(ctx, tx, q, target.account, activity.Delete, description)
	})
}

// logLinkEvent writes one audit row per company of the target account, all with the same description, so one event
// reads as one (AA-BR11). The companies come from the account access list, never from the employee row. No token.
func (s *Service) logLinkEvent(ctx context.Context, tx pgx.Tx, q *store.Queries, account, kind, description string) error {
	companies, err := q.ListAccountCompanyIDs(ctx, account)
	if err != nil {
		return fmt.Errorf("employee: list the companies of an account: %w", err)
	}
	return s.activity.LogTxCompanies(ctx, tx, companies, kind, description)
}

func (s *Service) readLinkSettings(ctx context.Context, tx pgx.Tx) (authsettings.LinkSettings, error) {
	return authsettings.ReadLinkSettings(ctx, s.linkReader, tx, s.now())
}

// whatsappOf is the digits of the employee phone for a `wa.me` link, or nil when the phone gives no number (AA-BR13).
func whatsappOf(e store.LockEmployeeForLinkRow, link authsettings.LinkSettings) *string {
	number := accountlink.WhatsAppNumber(e.Phone.String, link.DefaultCountryCode)
	if number == "" {
		return nil
	}
	return &number
}
