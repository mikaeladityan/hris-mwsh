package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Row issue codes of the Data Master import. The web maps each to a fixed Indonesian text. A param never holds
// cell text (platform BR26).
const (
	importCodeRequired     = "REQUIRED"
	importCodeInvalidCode  = "INVALID_CODE"
	importCodeTooLong      = "TOO_LONG"
	importCodeInvalidZone  = "INVALID_TIME_ZONE"
	importCodeInvalidOrder = "INVALID_SORT_ORDER"
	importCodeNoReference  = "REFERENCE_NOT_FOUND"
	importCodeDuplicateKey = "DUPLICATE_KEY"
	importCodeKeyExists    = "KEY_EXISTS"
	importCodeForbidden    = "NOT_PERMITTED" // a company row of a job whose actor lost `company:access:all` (BR53)
	importSampleRowCount   = 10
	importPayloadModule    = "settings"
)

var (
	// importCodePattern and importZonePattern are the shapes that the contract checks on the manual form
	// (SettingsCode, SettingsTimeZone). The import checks them again in the service (BR49).
	importCodePattern = regexp.MustCompile(`^[A-Z0-9_-]{1,20}$`)
	importZonePattern = regexp.MustCompile(`^[A-Za-z_]+(/[A-Za-z0-9_+-]+)+$`)
)

// importRow is one valid row as the run stores it: the source line and the cells by canonical header name. The
// payload holds codes and names, never ids, so the job resolves every reference again (BR51).
type importRow struct {
	Row   int               `json:"row"`
	Cells map[string]string `json:"cells"`
	// New is true when the preview saw the key as new. The job then only inserts the row, in both modes, so a key that
	// another writer made after the preview counts as `skipped` (BR51). A run made before this field has no mark: the
	// job then decides from the stored rows, as it did.
	New *bool `json:"new,omitempty"`
}

// plannedNew reports that the preview saw the key of the row as new.
func (r importRow) plannedNew() bool { return r.New != nil && *r.New }

// importLookups are the results of the batched reads of one preview (D09): one query per kind of reference or key.
type importLookups struct {
	// companies are the companies of the file in the scope of the actor, by code.
	companies map[string]string
	// activeTypes are the active location type codes.
	activeTypes map[string]bool
	// existing holds the keys of records that exist: the code, or the company id and the code.
	existing map[string]bool
}

// importLimits reads the row cap from the Settings parameter (BR43). The code holds no default: a missing value
// is an error of the deployment, not of the file.
func (s *Service) importLimits(ctx context.Context) (csvimport.Limits, error) {
	today, err := s.businessToday(ctx, store.New(s.pool))
	if err != nil {
		return csvimport.Limits{}, err
	}
	got, err := platformsettings.NewReader().Resolve(ctx, s.pool, hrsettings.KeyMasterDataImportMaxRows, platformsettings.Subject{}, today)
	if err != nil {
		return csvimport.Limits{}, fmt.Errorf("read %s: %w", hrsettings.KeyMasterDataImportMaxRows, err)
	}
	var maxRows int
	if err := json.Unmarshal(got.Value, &maxRows); err != nil {
		return csvimport.Limits{}, fmt.Errorf("read %s: %w", hrsettings.KeyMasterDataImportMaxRows, err)
	}
	return csvimport.Limits{MaxBytes: importMaxFileBytes, MaxRows: maxRows}, nil
}

// ImportUploadRules returns what the handler needs to read the upload: the column spec of the list and the limits
// (BR43). It checks the list and the company rule first, so a refused actor never reads a file. The handler calls
// csvimport.ReadUpload with the result and maps a *csvimport.FileError with its AppError method; the service stays
// free of net/http (routes → handler → service → store).
func (s *Service) ImportUploadRules(ctx context.Context, list string) (csvimport.Spec, csvimport.Limits, error) {
	_, def, err := importContext(ctx, list)
	if err != nil {
		return csvimport.Spec{}, csvimport.Limits{}, err
	}
	limits, err := s.importLimits(ctx)
	if err != nil {
		return csvimport.Spec{}, csvimport.Limits{}, err
	}
	return def.spec(), limits, nil
}

// PreviewImport is the review step of an import (BR50). It takes the table that the handler read with the rules of
// ImportUploadRules, checks every row, checks the keys and the references with batched queries, and stores a run in
// the state `previewed` with the valid rows as payload. It writes no master data row and no activity line.
func (s *Service) PreviewImport(ctx context.Context, list string, table *csvimport.Table) (contract.ResponseSettingsImportPreview, error) {
	user, def, err := importContext(ctx, list)
	if err != nil {
		return contract.ResponseSettingsImportPreview{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsImportPreview{}, err
	}
	lookups, err := s.importReadLookups(ctx, def, table, scope)
	if err != nil {
		return contract.ResponseSettingsImportPreview{}, err
	}

	review := checkImportRows(def, table, lookups)
	return s.storeImportPreview(ctx, user, def, table, review)
}

// importReview is the outcome of the row checks.
type importReview struct {
	issues  *csvimport.Issues
	valid   []importRow
	actions struct{ create, update, skip int }
}

// importReadLookups runs the batched reads of a preview: one query for each kind of reference or key (D09).
func (s *Service) importReadLookups(ctx context.Context, def importList, t *csvimport.Table, scope companyScope) (importLookups, error) {
	q := store.New(s.pool)
	lk := importLookups{companies: map[string]string{}, activeTypes: map[string]bool{}, existing: map[string]bool{}}
	codes := columnValues(t, "code")

	switch def.Name {
	case importCompanies:
		rows, err := q.ImportCompaniesByCodes(ctx, store.ImportCompaniesByCodesParams{Codes: codes, ScopeAll: true, CompanyIds: []string{}})
		if err != nil {
			return lk, fmt.Errorf("read companies: %w", err)
		}
		for _, c := range rows {
			lk.existing[c.Code] = true
		}
	case importLocations:
		companies, err := q.ImportCompaniesByCodes(ctx, store.ImportCompaniesByCodesParams{
			Codes: columnValues(t, "company_code"), ScopeAll: scope.all, CompanyIds: scope.ids,
		})
		if err != nil {
			return lk, fmt.Errorf("read companies: %w", err)
		}
		ids := make([]string, 0, len(companies))
		for _, c := range companies {
			lk.companies[c.Code] = c.ID
			ids = append(ids, c.ID)
		}
		keys, err := q.ImportLocationKeys(ctx, store.ImportLocationKeysParams{CompanyIds: ids, Codes: codes})
		if err != nil {
			return lk, fmt.Errorf("read locations: %w", err)
		}
		for _, k := range keys {
			lk.existing[locationKey(k.CompanyID, k.Code)] = true
		}
		types, err := q.ImportItemsByCodes(ctx, store.ImportItemsByCodesParams{Kind: kindLocationType, Codes: columnValues(t, "location_type_code")})
		if err != nil {
			return lk, fmt.Errorf("read location types: %w", err)
		}
		for _, it := range types {
			lk.activeTypes[it.Code] = it.Active
		}
	default:
		items, err := q.ImportItemsByCodes(ctx, store.ImportItemsByCodesParams{Kind: def.Kind, Codes: codes})
		if err != nil {
			return lk, fmt.Errorf("read reference items: %w", err)
		}
		for _, it := range items {
			lk.existing[it.Code] = true
		}
	}
	return lk, nil
}

func locationKey(companyID, code string) string { return companyID + "\x00" + code }

// columnValues returns the distinct non-empty cells of a column, so a query takes one array (D09).
func columnValues(t *csvimport.Table, column string) []string {
	i := t.Col(column)
	out := []string{}
	if i < 0 {
		return out
	}
	seen := map[string]bool{}
	for _, row := range t.Rows {
		if i < len(row.Cells) && row.Cells[i] != "" && !seen[row.Cells[i]] {
			seen[row.Cells[i]] = true
			out = append(out, row.Cells[i])
		}
	}
	return out
}

// checkImportRows validates every row of the file. A row with an ERROR issue is not valid. A key that exists is a
// WARNING and the row stays valid: its action depends on the mode chosen at execute (BR50).
func checkImportRows(def importList, t *csvimport.Table, lk importLookups) importReview {
	rv := importReview{issues: csvimport.NewIssues(0)}
	firstRowOf := map[string]int{}

	for _, row := range t.Rows {
		before := rv.issues.ErrorRows()
		csvimport.CheckRow(t, row, rv.issues)
		cells := map[string]string{}
		for i, h := range t.Headers {
			if i < len(row.Cells) {
				cells[h] = row.Cells[i]
			}
		}
		add := func(column, code string, sev csvimport.Severity, params map[string]string) {
			rv.issues.Add(csvimport.Issue{Row: row.Number, Column: column, Code: code, Severity: sev, Params: params})
		}
		key := checkImportCells(def, cells, lk, add)
		if key != "" {
			if first, dup := firstRowOf[key]; dup {
				add("code", importCodeDuplicateKey, csvimport.SeverityError, map[string]string{"first_row": strconv.Itoa(first)})
			} else {
				firstRowOf[key] = row.Number
			}
		}
		if rv.issues.ErrorRows() != before {
			continue
		}
		isNew := !(key != "" && lk.existing[key])
		if isNew {
			rv.actions.create++
		} else {
			add("code", importCodeKeyExists, csvimport.SeverityWarning, nil)
			rv.actions.update++
			rv.actions.skip++
		}
		rv.valid = append(rv.valid, importRow{Row: row.Number, Cells: cells, New: &isNew})
	}
	return rv
}

// checkImportCells applies the rules of the manual create to one row (BR49) and returns its key, or "" when the key
// cannot be formed. The checks never put cell text in an issue.
func checkImportCells(def importList, cells map[string]string, lk importLookups, add func(column, code string, sev csvimport.Severity, params map[string]string)) string {
	fail := func(column, code string, params map[string]string) {
		add(column, code, csvimport.SeverityError, params)
	}

	code := cells["code"]
	codeOK := checkImportCode(code, fail)
	switch def.Name {
	// An empty update column keeps the stored value, so it is allowed when the key already exists (BR46, AC67). A new
	// key needs every required column.
	case importCompanies:
		key := keyIf(codeOK, code)
		checkImportName(cells["legal_name"], "legal_name", key != "" && lk.existing[key], fail)
		return key
	case importLocations:
		companyOK := checkImportReference(cells["company_code"], "company_code", lk.companies[cells["company_code"]] != "", false, fail)
		key := ""
		if codeOK && companyOK {
			key = locationKey(lk.companies[cells["company_code"]], code)
		}
		keep := key != "" && lk.existing[key]
		checkImportName(cells["name"], "name", keep, fail)
		checkImportReference(cells["location_type_code"], "location_type_code", lk.activeTypes[cells["location_type_code"]], keep, fail)
		checkImportZone(cells["time_zone"], keep, fail)
		return key
	}
	key := keyIf(codeOK, code)
	checkImportName(cells["name"], "name", key != "" && lk.existing[key], fail)
	checkImportSortOrder(cells["sort_order"], fail)
	return key
}

func keyIf(ok bool, key string) string {
	if !ok {
		return ""
	}
	return key
}

// checkImportCode applies the code format of SettingsCode: empty is REQUIRED, a bad shape INVALID_CODE.
func checkImportCode(code string, fail func(column, code string, params map[string]string)) bool {
	switch {
	case code == "":
		fail("code", importCodeRequired, nil)
	case !importCodePattern.MatchString(code):
		fail("code", importCodeInvalidCode, nil)
	default:
		return true
	}
	return false
}

// checkImportName applies cleanName: 1 to 200 characters.
// An empty name passes when keep is true: the key exists and an update keeps the stored value (BR46).
func checkImportName(name, column string, keep bool, fail func(column, code string, params map[string]string)) {
	switch {
	case name == "" && keep:
	case name == "":
		fail(column, importCodeRequired, nil)
	case utf8.RuneCountInString(name) > nameMax:
		fail(column, importCodeTooLong, map[string]string{"max": strconv.Itoa(nameMax)})
	}
}

// checkImportReference gives one error for a reference that is empty, unknown, out of scope, or inactive: the
// three cases look the same (S05, BR48).
func checkImportReference(value, column string, found, keep bool, fail func(column, code string, params map[string]string)) bool {
	switch {
	case value == "" && keep:
		return true
	case value == "":
		fail(column, importCodeRequired, nil)
	case !found:
		fail(column, importCodeNoReference, nil)
	default:
		return true
	}
	return false
}

// checkImportZone applies the shape of SettingsTimeZone and the IANA check of checkTimeZone (BR29).
func checkImportZone(zone string, keep bool, fail func(column, code string, params map[string]string)) {
	switch {
	case zone == "" && keep:
	case zone == "":
		fail("time_zone", importCodeRequired, nil)
	case len(zone) > 64 || !importZonePattern.MatchString(zone):
		fail("time_zone", importCodeInvalidZone, nil)
	default:
		if _, err := time.LoadLocation(zone); err != nil {
			fail("time_zone", importCodeInvalidZone, nil)
		}
	}
}

// checkImportSortOrder applies sortOrderArg. An empty cell is valid: a create takes 0, an update keeps the value (BR46).
func checkImportSortOrder(raw string, fail func(column, code string, params map[string]string)) {
	if raw == "" {
		return
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > maxSortOrder {
		fail("sort_order", importCodeInvalidOrder, map[string]string{"max": strconv.Itoa(maxSortOrder)})
	}
}

// storeImportPreview builds the review body and stores the run in the state `previewed` for the uploader (BR50, BR54).
func (s *Service) storeImportPreview(ctx context.Context, user auth.User, def importList, t *csvimport.Table, rv importReview) (contract.ResponseSettingsImportPreview, error) {
	id := importrun.NewID()
	out := contract.ResponseSettingsImportPreview{
		ErrorRows: rv.issues.ErrorRows(), Headers: t.Headers, ImportId: id, Issues: importrun.IssuesOf(rv.issues),
		IssuesTotal: rv.issues.Total(), SampleRows: importSampleOf(rv.valid), TotalRows: len(t.Rows),
		ValidRows: len(rv.valid), WarningRows: rv.issues.WarningRows(),
	}
	out.Actions.Create, out.Actions.Update, out.Actions.Skip = rv.actions.create, rv.actions.update, rv.actions.skip

	var payload json.RawMessage
	if len(rv.valid) > 0 {
		b, err := json.Marshal(rv.valid)
		if err != nil {
			return out, fmt.Errorf("marshal import payload: %w", err)
		}
		payload = b
	}
	preview, err := json.Marshal(out)
	if err != nil {
		return out, fmt.Errorf("marshal import preview: %w", err)
	}
	run, err := importrun.NewStore(s.pool).WithClock(s.now).Create(ctx, s.pool, importrun.CreateParams{
		ID:        id,
		Scope:     importrun.Scope{Module: importPayloadModule, ImportType: def.Name, OwnerAccountID: user.ID},
		TotalRows: len(rv.valid), ChunkTotal: (len(rv.valid) + importChunkSize - 1) / importChunkSize,
		Preview: preview, Payload: payload,
	})
	if err != nil {
		return out, fmt.Errorf("create import run: %w", err)
	}
	out.ExpiresAt = jsontime.Time(run.ExpiresAt)
	return out, nil
}

func importSampleOf(valid []importRow) []contract.ImportSampleRow {
	n := min(len(valid), importSampleRowCount)
	out := make([]contract.ImportSampleRow, 0, n)
	for _, r := range valid[:n] {
		out = append(out, contract.ImportSampleRow{Cells: r.Cells, RowNumber: r.Row})
	}
	return out
}
