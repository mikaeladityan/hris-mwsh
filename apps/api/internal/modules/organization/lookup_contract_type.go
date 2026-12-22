package organization

import (
	"context"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
)

// lookupQuery is the validated paging and search of a lookup, with the echo of the response.
type lookupQuery struct {
	Page, Take int32
	Search     *string
	Echo       contract.QueryEcho
}

// LookupContractTypes lists every contract type, active and inactive, with the five lookup fields only (BR24).
// The route needs an active session and no permission key; the types are global, so no scope applies.
func (s *Service) LookupContractTypes(ctx context.Context, q lookupQuery) (contract.ResponseContractTypeList, error) {
	if _, err := requestUser(ctx); err != nil {
		return contract.ResponseContractTypeList{}, err
	}
	queries := store.New(s.pool)
	rows, err := queries.LookupContractTypes(ctx, store.LookupContractTypesParams{
		Search: textArg(q.Search), RowLimit: q.Take, RowOffset: (q.Page - 1) * q.Take,
	})
	if err != nil {
		return contract.ResponseContractTypeList{}, fmt.Errorf("lookup contract types: %w", err)
	}
	total, err := queries.CountLookupContractTypes(ctx, textArg(q.Search))
	if err != nil {
		return contract.ResponseContractTypeList{}, fmt.Errorf("count contract types: %w", err)
	}
	items := make([]contract.ResponseContractType, len(rows))
	for i, row := range rows {
		items[i] = toContractType(row.ID, row.Name, row.Category, row.DefaultMonths, row.Active)
	}
	return contract.ResponseContractTypeList{Items: items, Page: int(q.Page), Take: int(q.Take), Total: int(total), Query: q.Echo}, nil
}
