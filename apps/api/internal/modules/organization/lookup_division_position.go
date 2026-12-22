package organization

import (
	"context"
	"fmt"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// LookupDivisions lists every division with id, name, and active only (BR24). The route needs an active session
// and no permission key. A division is not company data, so no company scope applies.
func (s *Service) LookupDivisions(ctx context.Context, q lookupQuery) (contract.ResponseOrganizationLookupList, error) {
	if _, err := requestUser(ctx); err != nil {
		return contract.ResponseOrganizationLookupList{}, err
	}
	queries := store.New(s.pool)
	rows, err := queries.LookupDivisions(ctx, store.LookupDivisionsParams{
		Search: textArg(q.Search), RowLimit: q.Take, RowOffset: (q.Page - 1) * q.Take,
	})
	if err != nil {
		return contract.ResponseOrganizationLookupList{}, fmt.Errorf("lookup divisions: %w", err)
	}
	total, err := queries.CountLookupDivisions(ctx, textArg(q.Search))
	if err != nil {
		return contract.ResponseOrganizationLookupList{}, fmt.Errorf("count divisions: %w", err)
	}
	items := make([]contract.ResponseOrganizationLookupItem, len(rows))
	for i, row := range rows {
		items[i] = contract.ResponseOrganizationLookupItem{Id: row.ID, Name: row.Name, Active: row.Active}
	}
	return lookupList(items, int(total), q), nil
}

// LookupPositions lists the positions with id, name, and active only (BR24): no rank, no permission data. It
// leaves out a position that an assignment write can never save: a position whose every Role is protected
// (rbac.IsProtectedRole, the predicate of BR13: the developer Role, or a Role on a system position). The lookup
// needs no key, so it does not show those names to every active account. A position with no Role stays.
func (s *Service) LookupPositions(ctx context.Context, q lookupQuery) (contract.ResponseOrganizationLookupList, error) {
	if _, err := requestUser(ctx); err != nil {
		return contract.ResponseOrganizationLookupList{}, err
	}
	rows, err := store.New(s.pool).LookupPositionRoles(ctx, textArg(q.Search))
	if err != nil {
		return contract.ResponseOrganizationLookupList{}, fmt.Errorf("lookup positions: %w", err)
	}

	// The rows come ordered by position, so one pass groups the Roles of a position.
	visible := []contract.ResponseOrganizationLookupItem{}
	for i := 0; i < len(rows); {
		j, assignable := i, false
		for ; j < len(rows) && rows[j].ID == rows[i].ID; j++ {
			slug := ""
			if rows[j].RoleSlug.Valid {
				slug = rows[j].RoleSlug.String
			}
			if !rbac.IsProtectedRole(slug, rows[j].IsSystem) {
				assignable = true
			}
		}
		if assignable {
			visible = append(visible, contract.ResponseOrganizationLookupItem{Id: rows[i].ID, Name: rows[i].Name, Active: true})
		}
		i = j
	}

	start := min(int((q.Page-1)*q.Take), len(visible))
	end := min(start+int(q.Take), len(visible))
	return lookupList(visible[start:end], len(visible), q), nil
}

func lookupList(items []contract.ResponseOrganizationLookupItem, total int, q lookupQuery) contract.ResponseOrganizationLookupList {
	return contract.ResponseOrganizationLookupList{Items: items, Page: int(q.Page), Take: int(q.Take), Total: total, Query: q.Echo}
}

func (h handler) lookupDivisions(w http.ResponseWriter, r *http.Request) error {
	q, err := readLookupQuery(r.URL.Query())
	if err != nil {
		return err
	}
	out, err := h.svc.LookupDivisions(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) lookupPositions(w http.ResponseWriter, r *http.Request) error {
	q, err := readLookupQuery(r.URL.Query())
	if err != nil {
		return err
	}
	out, err := h.svc.LookupPositions(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
