package approval

import (
	"context"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Holders returns the ids of the active accounts that hold the permission key and have every company
// of companyIDs in scope, in id order (ADR 0035, S05). A system position holds every key and covers
// every company, as Settings does. `company:access:all` covers every company. An empty companyIDs is a
// scope that no company bounds, so only the all scope qualifies. excludeID leaves out one account
// (the maker); "" leaves out none. The result is empty, never nil, when nobody qualifies: the caller
// decides what no holder means (a refused submit, no notification).
func Holders(ctx context.Context, dbtx store.DBTX, permission string, companyIDs []string, excludeID string) ([]string, error) {
	if companyIDs == nil {
		companyIDs = []string{}
	}
	ids, err := store.New(dbtx).ListApprovalKeyHolders(ctx, store.ListApprovalKeyHoldersParams{
		ExcludeID:  db.TextOrNull(excludeID),
		Permission: permission,
		AllKey:     rbac.CompanyAccessAll,
		CompanyIds: companyIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("approval: list holders of %s: %w", permission, err)
	}
	return ids, nil
}

// KeyCompany is a permission key and one company: the unit of HoldersForPairs.
type KeyCompany struct{ Permission, CompanyID string }

// HoldersForPairs is Holders for many (key, company) pairs in one query (D09). Each company is a set of one. The map has
// an entry, possibly empty, for each pair that the caller passed. The ids of a pair are in id order.
func HoldersForPairs(ctx context.Context, dbtx store.DBTX, pairs []KeyCompany) (map[KeyCompany][]string, error) {
	out := make(map[KeyCompany][]string, len(pairs))
	if len(pairs) == 0 {
		return out, nil
	}
	permissions := make([]string, 0, len(pairs))
	companyIDs := make([]string, 0, len(pairs))
	for _, p := range pairs {
		if _, seen := out[p]; seen {
			continue
		}
		out[p] = []string{}
		permissions = append(permissions, p.Permission)
		companyIDs = append(companyIDs, p.CompanyID)
	}
	rows, err := store.New(dbtx).ListApprovalKeyHoldersByPair(ctx, store.ListApprovalKeyHoldersByPairParams{
		Permissions: permissions, CompanyIds: companyIDs, AllKey: rbac.CompanyAccessAll,
	})
	if err != nil {
		return nil, fmt.Errorf("approval: list holders of %d pairs: %w", len(permissions), err)
	}
	for _, r := range rows {
		k := KeyCompany{Permission: r.Permission, CompanyID: r.CompanyID}
		out[k] = append(out[k], r.AccountID)
	}
	return out, nil
}
