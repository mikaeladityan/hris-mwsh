package settings

import (
	"context"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// Import modes (BR45). `skip` is the default.
const (
	importModeSkip   = "skip"
	importModeUpdate = "update"
)

// importResult is the running result of a job. It is the contract body of a finished run, so the counters of the
// chunks done can be stored as they are and a retry goes on from them.
type importResult = contract.ResponseSettingsImportRunResult

// failRow counts a row that the job could not write and keeps its issue (the first 200, BR51). The issue holds the
// source line and the column, never a cell value.
func failRow(res *importResult, row int, column, code string) {
	res.Failed++
	res.IssuesTotal++
	if len(res.Issues) < csvimport.DefaultKeepIssues {
		col := column
		res.Issues = append(res.Issues, contract.ImportRowIssue{
			Code: code, Column: &col, RowNumber: row, Severity: contract.ImportIssueSeverity(csvimport.SeverityError),
		})
	}
}

// writeImportChunk writes the rows of one chunk with one statement per table (D09), inside the chunk transaction of
// the caller (BR49). A reference is resolved again here, so a company that vanished since the preview makes its
// rows `failed` (BR51). A key that another writer made in the meantime counts as `skipped`.
func writeImportChunk(ctx context.Context, q *store.Queries, def importList, rows []importRow, mode, actor string, scope companyScope, res *importResult) error {
	switch def.Name {
	case importCompanies:
		return writeCompanyChunk(ctx, q, rows, mode, actor, scope, res)
	case importLocations:
		return writeLocationChunk(ctx, q, rows, mode, actor, scope, res)
	}
	return writeItemChunk(ctx, q, def.Kind, rows, mode, actor, res)
}

// firstEmpty returns the column of the first (column, value) pair with an empty value, or "".
func firstEmpty(pairs ...[2]string) string {
	for _, p := range pairs {
		if p[1] == "" {
			return p[0]
		}
	}
	return ""
}

func writeCompanyChunk(ctx context.Context, q *store.Queries, rows []importRow, mode, actor string, scope companyScope, res *importResult) error {
	// The companies import needs `company:access:all` (BR53). The scope is read in this chunk transaction, so a key
	// that was revoked after the execute fails the rows and writes nothing (L142).
	if !scope.all {
		for _, r := range rows {
			failRow(res, r.Row, "code", importCodeForbidden)
		}
		return nil
	}
	codes := make([]string, 0, len(rows))
	for _, r := range rows {
		codes = append(codes, r.Cells["code"])
	}
	found, err := q.ImportCompaniesByCodes(ctx, store.ImportCompaniesByCodesParams{Codes: codes, ScopeAll: true, CompanyIds: []string{}})
	if err != nil {
		return fmt.Errorf("read companies: %w", err)
	}
	existing := map[string]bool{}
	for _, c := range found {
		existing[c.Code] = true
	}

	var ins, upd store.ImportInsertCompaniesParams
	ins.UpdatedBy = actor
	for _, r := range rows {
		code, name := r.Cells["code"], r.Cells["legal_name"]
		switch {
		case !existing[code] || r.plannedNew():
			if name == "" {
				failRow(res, r.Row, "legal_name", importCodeRequired)
				continue
			}
			ins.Codes, ins.LegalNames = append(ins.Codes, code), append(ins.LegalNames, name)
		case mode == importModeUpdate:
			upd.Codes, upd.LegalNames = append(upd.Codes, code), append(upd.LegalNames, name)
		default:
			res.Skipped++
		}
	}
	if len(ins.Codes) > 0 {
		got, err := q.ImportInsertCompanies(ctx, ins)
		if err != nil {
			return fmt.Errorf("insert companies: %w", err)
		}
		res.Created += len(got)
		res.Skipped += len(ins.Codes) - len(got)
	}
	if len(upd.Codes) > 0 {
		got, err := q.ImportUpdateCompanies(ctx, store.ImportUpdateCompaniesParams{UpdatedBy: actor, Codes: upd.Codes, LegalNames: upd.LegalNames})
		if err != nil {
			return fmt.Errorf("update companies: %w", err)
		}
		res.Updated += len(got)
		res.Skipped += len(upd.Codes) - len(got)
	}
	return nil
}

func writeLocationChunk(ctx context.Context, q *store.Queries, rows []importRow, mode, actor string, scope companyScope, res *importResult) error {
	companyCodes, typeCodes, codes := []string{}, []string{}, []string{}
	for _, r := range rows {
		companyCodes = append(companyCodes, r.Cells["company_code"])
		typeCodes = append(typeCodes, r.Cells["location_type_code"])
		codes = append(codes, r.Cells["code"])
	}
	companies, err := q.ImportCompaniesByCodes(ctx, store.ImportCompaniesByCodesParams{Codes: companyCodes, ScopeAll: scope.all, CompanyIds: scope.ids})
	if err != nil {
		return fmt.Errorf("read companies: %w", err)
	}
	companyID, companyIDs := map[string]string{}, []string{}
	for _, c := range companies {
		companyID[c.Code] = c.ID
		companyIDs = append(companyIDs, c.ID)
	}
	types, err := q.ImportItemsByCodes(ctx, store.ImportItemsByCodesParams{Kind: kindLocationType, Codes: typeCodes})
	if err != nil {
		return fmt.Errorf("read location types: %w", err)
	}
	typeID := map[string]string{}
	for _, t := range types {
		if t.Active {
			typeID[t.Code] = t.ID
		}
	}
	keys, err := q.ImportLocationKeys(ctx, store.ImportLocationKeysParams{CompanyIds: companyIDs, Codes: codes})
	if err != nil {
		return fmt.Errorf("read locations: %w", err)
	}
	existing := map[string]bool{}
	for _, k := range keys {
		existing[locationKey(k.CompanyID, k.Code)] = true
	}

	var ins, upd store.ImportInsertLocationsParams
	ins.UpdatedBy = actor
	for _, r := range rows {
		cid, ok := companyID[r.Cells["company_code"]]
		if !ok {
			failRow(res, r.Row, "company_code", importCodeNoReference)
			continue
		}
		// An empty type cell keeps the stored type in mode update (BR46); the review refused it for a new key.
		tid, ok := typeID[r.Cells["location_type_code"]]
		if !ok && r.Cells["location_type_code"] != "" {
			failRow(res, r.Row, "location_type_code", importCodeNoReference)
			continue
		}
		// A key that was new at the preview is only inserted, so a key made since then is `skipped` by the insert (BR51).
		exists := existing[locationKey(cid, r.Cells["code"])] && !r.plannedNew()
		target := &ins
		switch {
		case exists && mode == importModeUpdate:
			target = &upd
		case exists:
			res.Skipped++
			continue
		default:
			// A new record needs every required cell. The review let an empty cell pass for a key that existed then.
			if column := firstEmpty([2]string{"name", r.Cells["name"]}, [2]string{"location_type_code", tid},
				[2]string{"time_zone", r.Cells["time_zone"]}); column != "" {
				failRow(res, r.Row, column, importCodeRequired)
				continue
			}
		}
		target.CompanyIds = append(target.CompanyIds, cid)
		target.Codes = append(target.Codes, r.Cells["code"])
		target.Names = append(target.Names, r.Cells["name"])
		target.LocationTypeIds = append(target.LocationTypeIds, tid)
		target.TimeZones = append(target.TimeZones, r.Cells["time_zone"])
	}
	if len(ins.Codes) > 0 {
		got, err := q.ImportInsertLocations(ctx, ins)
		if err != nil {
			return fmt.Errorf("insert locations: %w", err)
		}
		res.Created += len(got)
		res.Skipped += len(ins.Codes) - len(got)
	}
	if len(upd.Codes) > 0 {
		// The insert and update parameter sets have the same fields, so one filled set serves both.
		upd.UpdatedBy = actor
		got, err := q.ImportUpdateLocations(ctx, store.ImportUpdateLocationsParams(upd))
		if err != nil {
			return fmt.Errorf("update locations: %w", err)
		}
		res.Updated += len(got)
		res.Skipped += len(upd.Codes) - len(got)
	}
	return nil
}

func writeItemChunk(ctx context.Context, q *store.Queries, kind string, rows []importRow, mode, actor string, res *importResult) error {
	codes := make([]string, 0, len(rows))
	for _, r := range rows {
		codes = append(codes, r.Cells["code"])
	}
	found, err := q.ImportItemsByCodes(ctx, store.ImportItemsByCodesParams{Kind: kind, Codes: codes})
	if err != nil {
		return fmt.Errorf("read reference items: %w", err)
	}
	existing := map[string]bool{}
	for _, it := range found {
		existing[it.Code] = true
	}

	ins := store.ImportInsertItemsParams{Kind: kind, UpdatedBy: actor}
	upd := store.ImportUpdateItemsParams{Kind: kind, UpdatedBy: actor}
	for _, r := range rows {
		code, name, order := r.Cells["code"], r.Cells["name"], r.Cells["sort_order"]
		switch {
		case !existing[code] || r.plannedNew():
			if name == "" {
				failRow(res, r.Row, "name", importCodeRequired)
				continue
			}
			ins.Codes, ins.Names, ins.SortOrders = append(ins.Codes, code), append(ins.Names, name), append(ins.SortOrders, order)
		case mode == importModeUpdate:
			upd.Codes, upd.Names, upd.SortOrders = append(upd.Codes, code), append(upd.Names, name), append(upd.SortOrders, order)
		default:
			res.Skipped++
		}
	}
	if len(ins.Codes) > 0 {
		got, err := q.ImportInsertItems(ctx, ins)
		if err != nil {
			return fmt.Errorf("insert reference items: %w", err)
		}
		res.Created += len(got)
		res.Skipped += len(ins.Codes) - len(got)
	}
	if len(upd.Codes) > 0 {
		got, err := q.ImportUpdateItems(ctx, upd)
		if err != nil {
			return fmt.Errorf("update reference items: %w", err)
		}
		res.Updated += len(got)
		res.Skipped += len(upd.Codes) - len(got)
	}
	return nil
}
