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
