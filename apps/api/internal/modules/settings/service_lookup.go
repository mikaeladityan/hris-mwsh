package settings

import (
	"context"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
)

// The lookup routes need an active session and no permission key (ADR 0036 decision 8, BR32). They
// return the four lookup fields of the active items only. Companies and locations follow the company
// scope of the actor (ADR 0035); a reference list is global.

func lookupList(items []contract.ResponseSettingsLookupItem, total int32, q listQuery) contract.ResponseSettingsLookupList {
	return contract.ResponseSettingsLookupList{Items: items, Page: int(q.Page), Take: int(q.Take), Total: int(total), Query: q.Echo}
}

// LookupCompanies lists the active companies in the scope of the actor.
func (s *Service) LookupCompanies(ctx context.Context, q listQuery) (contract.ResponseSettingsLookupList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsLookupList{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsLookupList{}, err
	}
	queries := store.New(s.pool)
	rows, err := queries.LookupCompanies(ctx, store.LookupCompaniesParams{
		ScopeAll: scope.all, CompanyIds: scope.ids, Search: textArg(q.Search), RowLimit: q.Take, RowOffset: offsetOf(q.Page, q.Take),
	})
	if err != nil {
		return contract.ResponseSettingsLookupList{}, fmt.Errorf("lookup companies: %w", err)
	}
	total, err := queries.CountLookupCompanies(ctx, store.CountLookupCompaniesParams{
		ScopeAll: scope.all, CompanyIds: scope.ids, Search: textArg(q.Search),
	})
	if err != nil {
		return contract.ResponseSettingsLookupList{}, fmt.Errorf("count lookup companies: %w", err)
	}
	items := make([]contract.ResponseSettingsLookupItem, len(rows))
	for i, row := range rows {
		items[i] = contract.ResponseSettingsLookupItem{Id: row.ID, Code: row.Code, Name: row.Name, Active: row.Active}
	}
	return lookupList(items, total, q), nil
}

// LookupLocations lists the active locations of the companies in the scope of the actor.
func (s *Service) LookupLocations(ctx context.Context, q listQuery) (contract.ResponseSettingsLookupList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsLookupList{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsLookupList{}, err
	}
	queries := store.New(s.pool)
	rows, err := queries.LookupLocations(ctx, store.LookupLocationsParams{
		ScopeAll: scope.all, CompanyIds: scope.ids, CompanyID: textArg(q.CompanyID), Search: textArg(q.Search),
		RowLimit: q.Take, RowOffset: offsetOf(q.Page, q.Take),
	})
	if err != nil {
		return contract.ResponseSettingsLookupList{}, fmt.Errorf("lookup locations: %w", err)
	}
	total, err := queries.CountLookupLocations(ctx, store.CountLookupLocationsParams{
		ScopeAll: scope.all, CompanyIds: scope.ids, CompanyID: textArg(q.CompanyID), Search: textArg(q.Search),
	})
	if err != nil {
		return contract.ResponseSettingsLookupList{}, fmt.Errorf("count lookup locations: %w", err)
	}
	items := make([]contract.ResponseSettingsLookupItem, len(rows))
	for i, row := range rows {
		items[i] = contract.ResponseSettingsLookupItem{Id: row.ID, Code: row.Code, Name: row.Name, Active: row.Active}
	}
	return lookupList(items, total, q), nil
}

// LookupReferenceItems lists the active items of one list kind. An unknown kind answers 404.
func (s *Service) LookupReferenceItems(ctx context.Context, kind string, q listQuery) (contract.ResponseSettingsLookupList, error) {
	queries := store.New(s.pool)
	if err := requireKind(ctx, queries, kind); err != nil {
		return contract.ResponseSettingsLookupList{}, err
	}
	rows, err := queries.LookupReferenceItems(ctx, store.LookupReferenceItemsParams{
		Kind: kind, Search: textArg(q.Search), RowLimit: q.Take, RowOffset: offsetOf(q.Page, q.Take),
	})
	if err != nil {
		return contract.ResponseSettingsLookupList{}, fmt.Errorf("lookup reference items: %w", err)
	}
	total, err := queries.CountLookupReferenceItems(ctx, store.CountLookupReferenceItemsParams{Kind: kind, Search: textArg(q.Search)})
	if err != nil {
		return contract.ResponseSettingsLookupList{}, fmt.Errorf("count lookup reference items: %w", err)
	}
	items := make([]contract.ResponseSettingsLookupItem, len(rows))
	for i, row := range rows {
		items[i] = contract.ResponseSettingsLookupItem{Id: row.ID, Code: row.Code, Name: row.Name, Active: row.Active}
	}
	return lookupList(items, total, q), nil
}
