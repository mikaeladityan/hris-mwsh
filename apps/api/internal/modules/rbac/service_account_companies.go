package rbac

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
)

// companyRequestLockNamespace is the first key of the idempotency lock of the company access PUT (D14).
// Rbac holds 7_301_001 to 7_301_003 and 7_302_001; Settings holds 7_303_001.
const companyRequestLockNamespace int32 = 7_304_001

// resultAccountCompanies is the result type that the PUT stores in settings_requests.
const resultAccountCompanies = "account_companies"

type companyOptionDTO struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	LegalName string `json:"legal_name"`
	Active    bool   `json:"active"`
}

// accountCompaniesDTO is ResponseRbacAccountCompanies.
type accountCompaniesDTO struct {
	CompanyIDs      []string           `json:"company_ids"`
	HasAllCompanies bool               `json:"has_all_companies"`
	Companies       []companyOptionDTO `json:"companies"`
}

// readAccountCompanies builds the response. A missing account is 404.
func readAccountCompanies(ctx context.Context, q *store.Queries, accountID string) (accountCompaniesDTO, error) {
	all, err := q.GetAccountCompanyAll(ctx, accountID)
	if isNoRows(err) {
		return accountCompaniesDTO{}, notFound("Akun tidak ditemukan")
	}
	if err != nil {
		return accountCompaniesDTO{}, fmt.Errorf("read company all: %w", err)
	}
	ids, err := q.ListAccountCompanyIds(ctx, accountID)
	if err != nil {
		return accountCompaniesDTO{}, fmt.Errorf("list account companies: %w", err)
	}
	options, err := q.ListActiveCompanyOptions(ctx)
	if err != nil {
		return accountCompaniesDTO{}, fmt.Errorf("list company options: %w", err)
	}
	out := accountCompaniesDTO{CompanyIDs: ids, HasAllCompanies: all, Companies: make([]companyOptionDTO, len(options))}
	for i, o := range options {
		out.Companies[i] = companyOptionDTO{ID: o.ID, Code: o.Code, LegalName: o.LegalName, Active: o.Active}
	}
	return out, nil
}

// GetAccountCompanies returns the company access list of one account (ADR 0035 §2).
func (s *Service) GetAccountCompanies(ctx context.Context, accountID string) (accountCompaniesDTO, error) {
	return readAccountCompanies(ctx, store.New(s.pool), accountID)
}

// ReplaceAccountCompanies replaces the whole list in one transaction (S11, ADR 0035 §2). The request
// lock is the first statement, so two parallel requests with one key run one after the other. It
// returns replayed true when the key already ran with the same body; the caller then writes no
// activity row. A rollback leaves the key free. The change applies on the next request of the account,
// because platform/rbac reads the list from Postgres each time (ADR 0035 §4).
func (s *Service) ReplaceAccountCompanies(ctx context.Context, actorID, accountID string, companyIDs []string, key string) (out accountCompaniesDTO, replayed bool, err error) {
	key = strings.ToLower(key)
	ids := slices.Clone(companyIDs)
	slices.Sort(ids)
	raw, err := json.Marshal(ids)
	if err != nil {
		return accountCompaniesDTO{}, false, fmt.Errorf("request hash: %w", err)
	}
	sum := sha256.Sum256(append([]byte("account.companies.replace:"+accountID+"\x00"), raw...))
	hash := sum[:]

	err = s.inTx(ctx, func(q *store.Queries) error {
		if err := q.TakeCompanyAccessRequestLock(ctx, store.TakeCompanyAccessRequestLockParams{
			Namespace: companyRequestLockNamespace, RequestKey: actorID + ":" + key,
		}); err != nil {
			return err
		}
		stored, err := q.GetCompanyAccessRequest(ctx, store.GetCompanyAccessRequestParams{AccountID: actorID, IdempotencyKey: key})
		switch {
		case err == nil:
			if !bytes.Equal(stored.RequestHash, hash) {
				return conflictCode("Kunci permintaan sudah dipakai untuk permintaan lain", "IDEMPOTENCY_KEY_REUSED")
			}
			replayed = true
			out, err = readAccountCompanies(ctx, q, accountID)
			return err
		case !isNoRows(err):
			return err
		}

		if _, err := q.LockTargetAccount(ctx, accountID); isNoRows(err) {
			return notFound("Akun tidak ditemukan")
		} else if err != nil {
			return err
		}
		current, err := q.ListAccountCompanyIds(ctx, accountID)
		if err != nil {
			return err
		}
		if err := assertCompaniesAssignable(ctx, q, ids, current); err != nil {
			return err
		}
		if err := q.DeleteAccountCompanies(ctx, accountID); err != nil {
			return err
		}
		if len(ids) > 0 {
			if err := q.InsertAccountCompanies(ctx, store.InsertAccountCompaniesParams{AccountID: accountID, CompanyIds: ids}); err != nil {
				return err
			}
		}
		if err := q.InsertCompanyAccessRequest(ctx, store.InsertCompanyAccessRequestParams{
			AccountID: actorID, IdempotencyKey: key, RequestHash: hash, ResultType: resultAccountCompanies, ResultID: accountID,
		}); err != nil {
			return err
		}
		out, err = readAccountCompanies(ctx, q, accountID)
		return err
	})
	if err != nil {
		return accountCompaniesDTO{}, false, wrap("replace account companies", err)
	}
	return out, replayed, nil
}

// assertCompaniesAssignable answers 422 for an unknown company, and for an inactive company that is
// not on the list yet. An inactive company already on the list may stay, so a replace of the whole
// list never fails on a company that was deactivated after the grant.
func assertCompaniesAssignable(ctx context.Context, q *store.Queries, ids, current []string) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.ListCompanyActiveByIds(ctx, ids)
	if err != nil {
		return err
	}
	known := make(map[string]bool, len(rows))
	for _, r := range rows {
		known[r.ID] = r.Active
	}
	for _, id := range ids {
		active, ok := known[id]
		switch {
		case !ok:
			return invalid("invalid_value", "Perusahaan tidak ditemukan", "company_ids")
		case !active && !slices.Contains(current, id):
			return invalid("invalid_value", "Perusahaan tidak aktif", "company_ids")
		}
	}
	return nil
}
