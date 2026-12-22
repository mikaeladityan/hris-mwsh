package rbac

import (
	"context"
	"fmt"
	"slices"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// Scope is the company scope of one request user (ADR 0035 §4). All is true when the user covers
// every company. Otherwise IDs is the access list, empty when the user has none.
type Scope struct {
	All bool
	IDs []string
}

// Allows reports whether the user may read and change the data of the company.
func (s Scope) Allows(companyID string) bool {
	return s.All || slices.Contains(s.IDs, companyID)
}

// Outside returns the ids that the scope does not allow, in the order given. It is nil when every id is allowed.
func (s Scope) Outside(ids []string) []string {
	var out []string
	for _, id := range ids {
		if !s.Allows(id) {
			out = append(out, id)
		}
	}
	return out
}

// CompanyScope returns the company scope of the user (ADR 0035 §2 to §4, BR28, S05).
//
// The key `company:access:all` gives the all scope with no query, so a company created later is
// covered (AC34). A system account passes the key check, so it holds the all scope too. Any other
// user gets the list from Postgres on each call; the list never travels in the token. In an act-as
// session auth.User holds the target (ID and Perms), so the scope is the one of the target.
func CompanyScope(ctx context.Context, db store.DBTX, user auth.User) (Scope, error) {
	if HasPerm(user, CompanyAccessAll) {
		return Scope{All: true}, nil
	}
	ids, err := store.New(db).ReadCompanyScope(ctx, user.ID)
	if err != nil {
		return Scope{}, fmt.Errorf("company scope: read list: %w", err)
	}
	return Scope{IDs: ids}, nil
}
