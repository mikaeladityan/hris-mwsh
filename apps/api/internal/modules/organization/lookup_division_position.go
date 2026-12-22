package organization

import (
	"context"
	"fmt"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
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
	return lookupList(items, total, q), nil
}

// LookupPositions lists every position with id, name, and active only (BR24): no rank, no permission data.
func (s *Service) LookupPositions(ctx context.Context, q lookupQuery) (contract.ResponseOrganizationLookupList, error) {
	if _, err := requestUser(ctx); err != nil {
		return contract.ResponseOrganizationLookupList{}, err
	}
	queries := store.New(s.pool)
	rows, err := queries.LookupPositions(ctx, store.LookupPositionsParams{
		Search: textArg(q.Search), RowLimit: q.Take, RowOffset: (q.Page - 1) * q.Take,
	})
	if err != nil {
		return contract.ResponseOrganizationLookupList{}, fmt.Errorf("lookup positions: %w", err)
	}
	total, err := queries.CountLookupPositions(ctx, textArg(q.Search))
	if err != nil {
		return contract.ResponseOrganizationLookupList{}, fmt.Errorf("count positions: %w", err)
	}
	items := make([]contract.ResponseOrganizationLookupItem, len(rows))
	for i, row := range rows {
		items[i] = contract.ResponseOrganizationLookupItem{Id: row.ID, Name: row.Name, Active: row.Active}
	}
	return lookupList(items, total, q), nil
}

func lookupList(items []contract.ResponseOrganizationLookupItem, total int32, q lookupQuery) contract.ResponseOrganizationLookupList {
	return contract.ResponseOrganizationLookupList{Items: items, Page: int(q.Page), Take: int(q.Take), Total: int(total), Query: q.Echo}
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
