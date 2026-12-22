package accountadmin

import (
	"context"
	"fmt"
	"slices"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// issue is one entry of the details of a 422 answer.
type issue struct {
	Code    string   `json:"code"`
	Path    []string `json:"path"`
	Message string   `json:"message"`
}

func invalidCompany(message string) error {
	return httpx.Validation("Validasi gagal", []issue{{Code: "invalid_value", Path: []string{"company_ids"}, Message: message}})
}

// AssertCompaniesAssignable checks a list of company ids that an actor wants to put on an account
// (ADR 0035 §5). The scope check runs first: an id outside the actor scope answers 404, whether or not the
// company exists, so the answer never tells an actor about a company outside its scope. Then an unknown
// company answers 422, and so does an inactive company that is not on current yet. An inactive company
// already on the list may stay, so a replace of the whole list never fails on a company that was
// deactivated after the grant. The caller owns the transaction.
func AssertCompaniesAssignable(ctx context.Context, d DBTX, scope rbac.Scope, ids, current []string) error {
	if len(scope.Outside(ids)) > 0 {
		return httpx.NotFound("Perusahaan tidak ditemukan", "")
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := store.New(d).ListCompanyActiveByIds(ctx, ids)
	if err != nil {
		return fmt.Errorf("accountadmin: read companies: %w", err)
	}
	known := make(map[string]bool, len(rows))
	for _, r := range rows {
		known[r.ID] = r.Active
	}
	for _, id := range ids {
		active, ok := known[id]
		switch {
		case !ok:
			return invalidCompany("Perusahaan tidak ditemukan")
		case !active && !slices.Contains(current, id):
			return invalidCompany("Perusahaan tidak aktif")
		}
	}
	return nil
}

// InsertCompanies adds the company ids to the access list of an account. A repeated id inserts once. An empty
// list writes nothing. The caller runs AssertCompaniesAssignable first and owns the transaction.
func InsertCompanies(ctx context.Context, d DBTX, accountID string, ids []string) error {
	distinct := slices.Compact(slices.Sorted(slices.Values(ids)))
	if len(distinct) == 0 {
		return nil
	}
	if err := store.New(d).InsertAccountCompanies(ctx, store.InsertAccountCompaniesParams{AccountID: accountID, CompanyIds: distinct}); err != nil {
		return fmt.Errorf("accountadmin: insert account companies: %w", err)
	}
	return nil
}
