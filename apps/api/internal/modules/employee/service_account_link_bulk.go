package employee

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// maxBulkLinkIDs is the size limit of one bulk run or preview (AA-AC19). The spec holds the same number.
const maxBulkLinkIDs = 200

// linkFacts are the facts that decide a skip. The bulk run reads them under the locks; the preview reads them without
// locks. One function gives the reason for both, so the two answers agree (AA-AC38).
type linkFacts struct {
	outOfScope, noAccount, own, resignDate, inactive, suspended, activated, linkLive bool
}

// skipReason is the first reason of the fixed order of flow.md → Bulk run: scope first, so no fact leaks. The
// resign date comes before the inactive status because it is the more specific cause. It reports false for an
// eligible target.
func (f linkFacts) skipReason() (contract.AccountLinkSkipReason, bool) {
	switch {
	case f.outOfScope:
		return contract.AccountLinkSkipReasonOUTOFSCOPE, true
	case f.noAccount:
		return contract.AccountLinkSkipReasonNOACCOUNT, true
	case f.own:
		return contract.AccountLinkSkipReasonOWNACCOUNT, true
	case f.resignDate:
		return contract.AccountLinkSkipReasonRESIGNDATESET, true
	case f.inactive:
		return contract.AccountLinkSkipReasonEMPLOYEEINACTIVE, true
	case f.suspended:
		return contract.AccountLinkSkipReasonACCOUNTSUSPENDED, true
	case f.activated:
		return contract.AccountLinkSkipReasonALREADYACTIVE, true
	case f.linkLive:
		return contract.AccountLinkSkipReasonLINKLIVE, true
	}
	return "", false
}

// lockSkipReason reads a refusal of lockLinkTarget as a skip reason: a scope miss or an unknown id, no account, or the
// own account. Any other error is not a skip.
func lockSkipReason(err error) (contract.AccountLinkSkipReason, bool) {
	var app *httpx.AppError
	if !errors.As(err, &app) {
		return "", false
	}
	switch {
	case app.Status == http.StatusNotFound && app.Message == employeeNotFound:
		return contract.AccountLinkSkipReasonOUTOFSCOPE, true
	case app.Status == http.StatusNotFound && app.Message == noAccountMessage:
		return contract.AccountLinkSkipReasonNOACCOUNT, true
	case app.Status == http.StatusForbidden && app.Message == ownAccountMessage:
		return contract.AccountLinkSkipReasonOWNACCOUNT, true
	}
	return "", false
}

// checkLinkIDs refuses a selection that the spec already refuses, so a direct caller of the service gets the same
// answer: 1 to 200 ids with no repeat (AA-AC19).
func checkLinkIDs(ids []string) error {
	if len(ids) == 0 || len(ids) > maxBulkLinkIDs {
		return invalid("invalid_value", fmt.Sprintf("Pilih 1 sampai %d karyawan", maxBulkLinkIDs), "employee_ids")
	}
	seen := make(map[string]struct{}, len(ids))
	for i, id := range ids {
		if _, dup := seen[id]; dup {
			return invalid("invalid_value", "Karyawan tidak boleh dipilih dua kali", "employee_ids", i)
		}
		seen[id] = struct{}{}
	}
	return nil
}

// PreviewAccountLinks tells which of the exact ids can get a link now. It applies the skip rules of the bulk run, reads
// the rows without locks, and writes nothing. It is advisory: the bulk run decides again under the locks. An item holds
// only the id and the reason (S09). The own account is a skip (AA-AC38).
func (s *Service) PreviewAccountLinks(ctx context.Context, ids []string) (contract.ResponseAccountLinkPreview, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseAccountLinkPreview{}, err
	}
	if err := checkLinkIDs(ids); err != nil {
		return contract.ResponseAccountLinkPreview{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return contract.ResponseAccountLinkPreview{}, err
	}
	rows, err := store.New(s.pool).ListLinkPreviewFacts(ctx, ids)
	if err != nil {
		return contract.ResponseAccountLinkPreview{}, fmt.Errorf("employee: read the link preview facts: %w", err)
	}
	byID := make(map[string]store.ListLinkPreviewFactsRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}

	out := contract.ResponseAccountLinkPreview{Items: make([]contract.ResponseAccountLinkPreviewItem, 0, len(ids))}
	for _, id := range ids {
		row, found := byID[id]
		facts := linkFacts{outOfScope: !found || !scope.Allows(row.CompanyID)}
		if !facts.outOfScope {
			facts = linkFacts{
				noAccount: !row.AccountID.Valid, own: row.AccountID.Valid && row.AccountID.String == user.ID,
				resignDate: row.ResignDate.Valid, inactive: row.Status == store.EmployeeStatusINACTIVE,
				suspended: row.AccountStatus == string(store.STATUSSUSPENDED), activated: row.Activated, linkLive: row.LinkLive,
			}
		}
		item := contract.ResponseAccountLinkPreviewItem{EmployeeId: id}
		if reason, skip := facts.skipReason(); skip {
			item.SkipReason = &reason
		} else {
			out.Eligible++
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// BulkAccountLinks makes an ACTIVATE link for each id, one transaction per id, in the request order (AA-BR14). A skip
// or a failure of one id never stops the run and never gives a 404 for the run, so a mix of ids leaks nothing (S09).
// The call counts 1 against the actor limit, taken before the first transaction. There is no idempotency: a lost answer
// cannot be replayed, because the plain tokens are in no store (flow.md → Bulk run).
func (s *Service) BulkAccountLinks(ctx context.Context, ids []string) (contract.ResponseAccountLinkBulk, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseAccountLinkBulk{}, err
	}
	if err := checkLinkIDs(ids); err != nil {
		return contract.ResponseAccountLinkBulk{}, err
	}
	if err := s.countLink(ctx, user.ID); err != nil {
		return contract.ResponseAccountLinkBulk{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return contract.ResponseAccountLinkBulk{}, err
	}
	rows, err := store.New(s.pool).ListLinkRunNames(ctx, store.ListLinkRunNamesParams{
		TypeCode: placement.PrimaryTypeCode, Today: pgDate(s.businessDate()), Ids: ids,
	})
	if err != nil {
		return contract.ResponseAccountLinkBulk{}, fmt.Errorf("employee: read the link run names: %w", err)
	}
	personal := make(map[string]store.ListLinkRunNamesRow, len(rows))
	for _, row := range rows {
		personal[row.ID] = row
	}

	out := contract.ResponseAccountLinkBulk{Items: make([]contract.ResponseAccountLinkBulkItem, 0, len(ids))}
	out.Counts.Selected = len(ids)
	for _, id := range ids {
		item := s.bulkItem(ctx, user, id)
		switch item.Result {
		case contract.ResponseAccountLinkBulkItemResultCREATED:
			out.Counts.Created++
		case contract.ResponseAccountLinkBulkItemResultSKIPPED:
			out.Counts.Skipped++
		default:
			out.Counts.Failed++
		}
		// The personal columns come from the one read before the run. They go out only for an id that the scope allowed
		// at the start and whose scope the run confirmed under the locks: a CREATED item, or a SKIPPED item with a reason
		// other than OUT_OF_SCOPE. A FAILED item has an unknown scope, so it holds none (S09).
		row, found := personal[id]
		inScope := found && scope.Allows(row.CompanyID) && scopeConfirmed(item)
		if inScope {
			number, name, division := row.EmployeeNumber, row.FullName, row.DivisionName
			item.EmployeeNumber, item.FullName, item.DivisionName = &number, &name, &division
			if row.Phone.Valid {
				phone := row.Phone.String
				item.Phone = &phone
			}
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// scopeConfirmed reports whether the item went through the scope check under the locks and passed it. Only a CREATED
// item and a SKIPPED item with a reason after the scope reason did. A FAILED item may have failed before that check.
func scopeConfirmed(item contract.ResponseAccountLinkBulkItem) bool {
	switch item.Result {
	case contract.ResponseAccountLinkBulkItemResultCREATED:
		return true
	case contract.ResponseAccountLinkBulkItemResultSKIPPED:
		return item.SkipReason != nil && *item.SkipReason != contract.AccountLinkSkipReasonOUTOFSCOPE
	}
	return false
}

// bulkItem runs one id in its own transaction: both locks, every fact read again, then the issue. The result has no
// personal column; the caller adds them for an in-scope id.
func (s *Service) bulkItem(ctx context.Context, user auth.User, id string) contract.ResponseAccountLinkBulkItem {
	item := contract.ResponseAccountLinkBulkItem{EmployeeId: id}
	skip := func(reason contract.AccountLinkSkipReason) {
		item.Result = contract.ResponseAccountLinkBulkItemResultSKIPPED
		item.SkipReason = &reason
	}
	err := s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		target, err := s.lockLinkTarget(ctx, tx, q, id)
		if reason, ok := lockSkipReason(err); ok {
			skip(reason)
			return nil
		}
		if err != nil {
			return err
		}
		account, err := q.GetAccountForLink(ctx, target.account)
		if errors.Is(err, pgx.ErrNoRows) {
			skip(contract.AccountLinkSkipReasonNOACCOUNT)
			return nil
		}
		if err != nil {
			return fmt.Errorf("employee: read account: %w", err)
		}
		state, err := accountlink.ReadState(ctx, tx, target.account)
		if err != nil {
			return err
		}
		facts := linkFacts{
			resignDate: target.employee.ResignDate.Valid, inactive: target.employee.Status == store.EmployeeStatusINACTIVE,
			suspended: account.Status == store.STATUSSUSPENDED, activated: account.Activated, linkLive: state.State == accountlink.StateLive,
		}
		if reason, ok := facts.skipReason(); ok {
			skip(reason)
			return nil
		}
		issued, link, err := s.issueLink(ctx, tx, q, user, target, "")
		if reason, ok := lockSkipReason(err); ok { // the account vanished between the read and the issue
			skip(reason)
			return nil
		}
		if err != nil {
			return err
		}
		purpose := contract.AccountLinkPurpose(issued.Purpose)
		token, expires := issued.Token, jsontime.Time(issued.ExpiresAt)
		item.Result = contract.ResponseAccountLinkBulkItemResultCREATED
		item.Token, item.Purpose, item.ExpiresAt = &token, &purpose, &expires
		item.WhatsappNumber = whatsappOf(target.employee, link)
		return nil
	})
	if err != nil {
		// The transaction rolled back, so the item has no link. The log line holds the id and the error, no token.
		s.log.ErrorContext(ctx, "account link bulk item failed", "employee_id", id, "error", err)
		return contract.ResponseAccountLinkBulkItem{EmployeeId: id, Result: contract.ResponseAccountLinkBulkItemResultFAILED}
	}
	return item
}
