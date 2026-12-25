package employee

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// CodeImportParametersRequired is the error of a Talenta file that has no usable company or work arrangement
// parameter (BR45, AC93).
const CodeImportParametersRequired = "IMPORT_PARAMETERS_REQUIRED"

// referenceAttempts is how many times the upload tries a new batch reference after a taken one (D03).
const referenceAttempts = 5

// ImportFileRules returns the header spec and the limits that the upload handler gives to the platform upload reader: the
// fixed file limit and the Settings row limit `employee.import.max_rows`. The handler reads it before the file, so the
// row limit of the moment applies to the read (BR60). The service stays free of net/http.
func (s *Service) ImportFileRules(ctx context.Context) (csvimport.Spec, csvimport.Limits, error) {
	maxRows, err := s.hr.ImportMaxRows(ctx, s.pool, s.businessDate())
	if err != nil {
		return csvimport.Spec{}, csvimport.Limits{}, fmt.Errorf("employee import: read the row limit: %w", err)
	}
	return ImportSpec(), csvimport.Limits{MaxBytes: ImportMaxFileBytes, MaxRows: maxRows}, nil
}

// StageImportInput is one upload: the table that the platform upload reader read with `ImportSpec` and, for a Talenta
// file only, the two batch parameters (BR45).
type StageImportInput struct {
	Table           *csvimport.Table
	CompanyCode     string
	WorkArrangement string
}

// importEnv holds what the rules of one row read besides the row: the Settings values, the uploader, the company
// scope, and the batched lookups.
type importEnv struct {
	rules           ImportRules
	lk              *importLookups
	scope           rbac.Scope
	uploader        auth.User
	talenta         bool
	maxNewPositions int
	// nameRules are the rules of `name_tidy.rules`, read once per file (BR77). The row rules tidy with them.
	nameRules nametidy.Rules
}

// importSeen is the state that the rows of one file share: the numbers and emails of earlier rows (AC72), and the
// new position names that the limit of BR50 counts.
type importSeen struct {
	numbers, emails, newPositions map[string]bool
}

// stagedRow is the result of the rules for one row: the state, the issues, the stored cells, and the derived values.
type stagedRow struct {
	number int
	state  contract.EmployeeImportRowState
	issues []ImportIssue
	// cells are the stored raw cells in the order of importColumns: trimmed, the email in lower case, cut to the
	// column limit. An empty string is a null cell.
	cells []string
	tidy  ImportTidy

	numberValue                         string
	isResigned                          bool
	createsPosition, createsJabatan     bool
	companyID, divisionID, positionID   string
	locationID, typeID, arrangementID   string
	managerID                           string
	divisionName, positionKey, position string
}

func (r *stagedRow) has(column contract.EmployeeImportColumn) bool {
	return slices.ContainsFunc(r.issues, func(i ImportIssue) bool { return i.Column == column })
}

// add records an issue unless the cell already has one: a cell has at most one issue (the first problem wins).
func (r *stagedRow) add(severity contract.EmployeeImportIssueSeverity, column contract.EmployeeImportColumn, code contract.EmployeeImportIssueCode) {
	if !r.has(column) {
		r.issues = append(r.issues, ImportIssue{Severity: severity, Column: column, Code: code})
	}
}

func (r *stagedRow) failed() bool { return r.count(contract.EmployeeImportIssueSeverityERROR) > 0 }

func (r *stagedRow) count(severity contract.EmployeeImportIssueSeverity) int {
	n := 0
	for _, i := range r.issues {
		if i.Severity == severity {
			n++
		}
	}
	return n
}

func (r *stagedRow) hasWarning() bool {
	return r.state == contract.EmployeeImportRowStateREADY && r.count(contract.EmployeeImportIssueSeverityWARNING) > 0
}

// evaluateImportRow applies every rule of the preview to one row (BR25, BR28, BR34, BR42, BR45 to BR51). It reads
// no database: the lookups hold the answers. A cell has at most one issue, and a message never holds a cell value.
func evaluateImportRow(row ImportRow, env *importEnv, seen *importSeen) *stagedRow {
	const (
		fail = contract.EmployeeImportIssueSeverityERROR
		warn = contract.EmployeeImportIssueSeverityWARNING
	)
	lk := env.lk
	r := &stagedRow{number: row.Number, tidy: TidyImportRow(row, env.nameRules), cells: storedCells(row)}
	r.issues = ValidateImportRow(row, env.rules)
	filled := func(key contract.EmployeeImportColumn) bool { return strings.TrimSpace(row.Value(key)) != "" }
	free := func(key contract.EmployeeImportColumn) bool { return filled(key) && !r.has(key) }

	if resign := strings.TrimSpace(row.Value(contract.EmployeeImportColumnResignDate)); resign != "" && !r.has(contract.EmployeeImportColumnResignDate) {
		_, r.isResigned = parseImportDate(resign)
	}

	// The employee number (BR34, BR42): a repeated number is an error; a number that an employee holds is a
	// DUPLICATE row, but only when nothing else is wrong with the row.
	duplicate := false
	if free(contract.EmployeeImportColumnEmployeeNumber) {
		number := r.tidy.EmployeeNumber
		r.numberValue = number
		switch {
		case seen.numbers[number]:
			r.add(fail, contract.EmployeeImportColumnEmployeeNumber, contract.EmployeeImportIssueCodeNUMBERREPEATEDINFILE)
		case lk.takenNumbers[number]:
			duplicate = true
		}
		seen.numbers[number] = true
	}
	if duplicate && !r.failed() {
		r.state, r.issues = contract.EmployeeImportRowStateDUPLICATE, nil
		return r
	}

	// The login email (BR28, BR34): an account holds it, or an earlier row of the file has it.
	if free(contract.EmployeeImportColumnEmail) {
		email := strings.ToLower(strings.TrimSpace(row.Value(contract.EmployeeImportColumnEmail)))
		if lk.takenEmails[email] || seen.emails[email] {
			r.add(fail, contract.EmployeeImportColumnEmail, contract.EmployeeImportIssueCodeEMAILTAKEN)
		}
		seen.emails[email] = true
	}

	// The master data (BR25, BR28, BR45). A company outside the list reads like an unknown code (AB17).
	if free(contract.EmployeeImportColumnCompanyCode) {
		company, ok := lk.companies[strings.ToUpper(strings.TrimSpace(row.Value(contract.EmployeeImportColumnCompanyCode)))]
		if !ok || !env.scope.Allows(company.ID) {
			r.add(fail, contract.EmployeeImportColumnCompanyCode, contract.EmployeeImportIssueCodeCOMPANYNOTFOUND)
		} else {
			r.companyID = company.ID
		}
	}
	if free(contract.EmployeeImportColumnDivision) {
		if r.divisionID = lk.divisions.find(row.Value(contract.EmployeeImportColumnDivision)); r.divisionID == "" {
			r.add(fail, contract.EmployeeImportColumnDivision, contract.EmployeeImportIssueCodeDIVISIONNOTFOUND)
		} else {
			r.divisionName = lk.divisionNames[r.divisionID]
		}
	}
	if free(contract.EmployeeImportColumnLocationCode) && r.companyID != "" {
		if index := lk.locations[r.companyID]; index != nil {
			r.locationID = index.find(row.Value(contract.EmployeeImportColumnLocationCode))
		}
		if r.locationID == "" {
			r.add(fail, contract.EmployeeImportColumnLocationCode, contract.EmployeeImportIssueCodeLOCATIONNOTFOUND)
		}
	}
	if free(contract.EmployeeImportColumnEmployeeType) {
		if r.typeID = lk.employeeTypes.find(row.Value(contract.EmployeeImportColumnEmployeeType)); r.typeID == "" {
			r.add(fail, contract.EmployeeImportColumnEmployeeType, contract.EmployeeImportIssueCodeEMPLOYEETYPENOTFOUND)
		}
	}
	if free(contract.EmployeeImportColumnWorkArrangement) {
		if r.arrangementID = lk.workArrangements.find(row.Value(contract.EmployeeImportColumnWorkArrangement)); r.arrangementID == "" {
			r.add(fail, contract.EmployeeImportColumnWorkArrangement, contract.EmployeeImportIssueCodeWORKARRANGEMENTNOTFOUND)
		}
	}

	// A name of fewer than 3 letters gives no username (BR58 item 6): a warning. A taken candidate is not known before
	// the publish, so only a name with no candidate at all is warned about here.
	if r.tidy.FullName != "" && len(accountadmin.UsernameCandidates(r.tidy.FullName)) == 0 {
		r.add(warn, contract.EmployeeImportColumnFullName, contract.EmployeeImportIssueCodeUSERNAMENOTGENERATED)
	}

	// The same name and birth date in the company, with another number or none (BR34): a warning to acknowledge.
	if r.companyID != "" && r.tidy.FullName != "" && free(contract.EmployeeImportColumnBirthDate) {
		if birth, ok := parseImportDate(strings.TrimSpace(row.Value(contract.EmployeeImportColumnBirthDate))); ok {
			if lk.nameBirth[nameBirthKey(r.companyID, r.tidy.FullName, pgtype.Date{Time: birth, Valid: true})] {
				r.add(warn, contract.EmployeeImportColumnFullName, contract.EmployeeImportIssueCodePOSSIBLEDUPLICATEPERSON)
			}
		}
	}

	// The manager (BR51): a miss is a warning and the manager stays empty. A manager of the same file is not found.
	if manager := strings.TrimSpace(row.Value(contract.EmployeeImportColumnManagerNumber)); manager != "" && r.companyID != "" {
		if m, ok := lk.managersByNumber[managerKey(r.companyID, normalizeFileNumber(manager))]; ok {
			r.managerID = m.id
		} else if byName := lk.managersByName[managerKey(r.companyID, normalizeImportText(manager))]; env.talenta && len(byName) == 1 {
			r.managerID = byName[0].id
		}
		if r.managerID == "" {
			r.add(warn, contract.EmployeeImportColumnManagerNumber, contract.EmployeeImportIssueCodeMANAGERNOTFOUND)
		}
	}

	// The position and the Jabatan (BR50), last: a row with an error takes no slot of the new-position limit.
	if r.divisionID != "" && free(contract.EmployeeImportColumnPosition) && !r.failed() {
		env.resolvePosition(r, seen)
	}

	r.state = contract.EmployeeImportRowStateREADY
	if r.failed() {
		r.state = contract.EmployeeImportRowStateERROR
	}
	return r
}

// resolvePosition applies BR50 to a row whose division exists: an existing position and Jabatan must be assignable
// by the uploader (AC56); a missing one is created at publish when the uploader holds the keys (AC97), at most
// `max_new_positions` new positions in one file (AC98).
func (env *importEnv) resolvePosition(r *stagedRow, seen *importSeen) {
	const (
		fail = contract.EmployeeImportIssueSeverityERROR
		warn = contract.EmployeeImportIssueSeverityWARNING
		col  = contract.EmployeeImportColumnPosition
	)
	r.positionKey = normalizeImportText(r.tidy.Position)
	r.position = r.tidy.Position
	position, found := env.lk.positions[r.positionKey]
	canRole := rbac.HasPerm(env.uploader, rbac.SystemRoleManage)
	switch {
	case found && position.isSystem:
		r.add(fail, col, contract.EmployeeImportIssueCodeINVALIDVALUE)
	case found:
		r.positionID = position.id
		if role, ok := position.roles[r.divisionID]; ok {
			if !roleAssignable(env.uploader.Perms, env.uploader.IsSystem, role, position.isSystem) {
				r.add(fail, col, contract.EmployeeImportIssueCodeJABATANNOTASSIGNABLE)
			}
		} else if !canRole {
			r.add(fail, col, contract.EmployeeImportIssueCodeJABATANCREATEFORBIDDEN)
		} else {
			r.createsJabatan = true
			r.add(warn, col, contract.EmployeeImportIssueCodeNEWJABATAN)
		}
	case !canRole || !rbac.HasPerm(env.uploader, rbac.SystemPositionManage):
		r.add(fail, col, contract.EmployeeImportIssueCodeJABATANCREATEFORBIDDEN)
	case !seen.newPositions[r.positionKey] && len(seen.newPositions) >= env.maxNewPositions:
		r.add(fail, col, contract.EmployeeImportIssueCodeNEWPOSITIONLIMIT)
	default:
		seen.newPositions[r.positionKey] = true
		r.createsPosition, r.createsJabatan = true, true
		r.add(warn, col, contract.EmployeeImportIssueCodeNEWPOSITION)
	}
}

// storedCells returns the cells of a row as the staging stores them (api.md: trimmed, empty is null): the email in
// lower case, each cell cut to the limit of its column so that a too-long cell is an error row and not a database
// error. The content hash reads these values.
func storedCells(row ImportRow) []string {
	out := make([]string, len(importColumns))
	for i, column := range importColumns {
		value := strings.TrimSpace(row.Cells[i])
		if column.Key == contract.EmployeeImportColumnEmail {
			value = strings.ToLower(value)
		}
		if limit := importCellLimit(column.Key); utf8.RuneCountInString(value) > limit {
			value = string([]rune(value)[:limit])
		}
		out[i] = value
	}
	return out
}

// StageImport is the upload service (flow.md → Upload and staging sequence, BR24 to BR28, BR34, BR42 to BR51): one
// transaction reads Settings and the scope, reads every lookup in a fixed number of batched statements, checks each
// row in pure code, then writes one batch row and one statement for all rows. It answers the batch summary. A file
// or header error rolls nothing back because nothing was written yet. The uploader is the request user.
func (s *Service) StageImport(ctx context.Context, in StageImportInput) (contract.ResponseEmployeeImportBatch, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseEmployeeImportBatch{}, err
	}
	if in.Table == nil {
		return contract.ResponseEmployeeImportBatch{}, errors.New("employee import: no table to stage")
	}
	// The format is the header that `Spec.Choose` matched (BR45, BR69). A Talenta file reads into the same 27 cells and
	// its 8 discarded columns are dropped here, before any check, log, or stage (S19).
	rows := ImportRowsFromTable(in.Table)
	source := contract.HRISTEMPLATE
	if isTalentaHeader(in.Table.Headers) {
		source = contract.TALENTA
	}
	talenta := source == contract.TALENTA
	companyParam := strings.ToUpper(strings.TrimSpace(in.CompanyCode))
	arrangementParam := strings.TrimSpace(in.WorkArrangement)
	if talenta && (companyParam == "" || arrangementParam == "") {
		return contract.ResponseEmployeeImportBatch{}, httpx.BadRequest("Berkas Talenta memerlukan perusahaan dan pola kerja", CodeImportParametersRequired)
	}

	// BR77, BR79: one read of the rules per file, before the transaction (decision D2). A missing value fails the
	// upload with 500 and stages nothing.
	// The business date is taken once: the rules, the Settings reads, and the row checks all use this one day.
	today := s.businessDate()
	nameRules, err := s.nameTidyRules(ctx, today)
	if err != nil {
		return contract.ResponseEmployeeImportBatch{}, err
	}

	var out contract.ResponseEmployeeImportBatch
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		required, err := s.hr.RequiredFields(ctx, tx, today)
		if err != nil {
			return fmt.Errorf("employee import: read the required fields: %w", err)
		}
		maxNew, err := s.hr.ImportMaxNewPositions(ctx, tx, today)
		if err != nil {
			return fmt.Errorf("employee import: read the new position limit: %w", err)
		}
		expiryDays, err := s.hr.ImportExpiryDays(ctx, tx, today)
		if err != nil {
			return fmt.Errorf("employee import: read the expiry days: %w", err)
		}
		if talenta {
			// A Talenta file has no company or work arrangement column: the batch parameters fill both cells (BR45).
			company, arrangement := importColumnAt(contract.EmployeeImportColumnCompanyCode), importColumnAt(contract.EmployeeImportColumnWorkArrangement)
			for _, row := range rows {
				row.Cells[company], row.Cells[arrangement] = companyParam, arrangementParam
			}
		}
		scope, err := rbac.CompanyScope(ctx, tx, user)
		if err != nil {
			return err
		}
		lk, err := s.readImportLookups(ctx, tx, rows, talenta, nameRules)
		if err != nil {
			return err
		}
		params := store.InsertImportBatchParams{
			UploaderAccountID: user.ID, UploaderName: user.Email, TemplateVersion: ImportTemplateVersion,
			SourceFormat: store.EmployeeImportSource(source),
		}
		if talenta {
			// An unknown company, a company outside the list, and an unknown work arrangement answer the same way.
			company, ok := lk.companies[companyParam]
			arrangement := lk.workArrangements.find(arrangementParam)
			if !ok || !scope.Allows(company.ID) || arrangement == "" {
				return httpx.BadRequest("Perusahaan atau pola kerja tidak ditemukan", CodeImportParametersRequired)
			}
			params.BatchCompanyID = pgtype.Text{String: company.ID, Valid: true}
			params.DefaultWorkArrangementID = pgtype.Text{String: arrangement, Valid: true}
		}

		env := &importEnv{
			rules: ImportRules{SettingsFields: required, Today: today, CompanyCodes: lk.companyCodes},
			lk:    lk, scope: scope, uploader: user, talenta: talenta, maxNewPositions: maxNew,
			nameRules: nameRules,
		}
		seen := &importSeen{numbers: map[string]bool{}, emails: map[string]bool{}, newPositions: map[string]bool{}}
		staged := make([]*stagedRow, len(rows))
		for i, row := range rows {
			staged[i] = evaluateImportRow(row, env, seen)
		}

		summary := summarizeStaged(staged)
		params.ContentHash = stagedContentHash(staged)
		params.TotalRows, params.ReadyRows, params.DuplicateRows = summary.total, summary.ready, summary.duplicate
		params.WarningRows, params.ErrorRows = summary.warning, summary.errored
		params.NewPositionCount, params.NewJabatanCount = summary.newPositions, summary.newJabatan
		params.ResignCount, params.FileNumberCount, params.AutoNumberCount = summary.resign, summary.fileNumber, summary.autoNumber

		var batch store.InsertImportBatchRow
		for attempt := 0; ; attempt++ {
			if attempt == referenceAttempts {
				return errors.New("employee import: no free batch reference")
			}
			if params.Reference, err = newBatchReference(); err != nil {
				return err
			}
			if batch, err = q.InsertImportBatch(ctx, params); err == nil {
				break
			} else if !errors.Is(err, pgx.ErrNoRows) { // no row: the reference was taken
				return fmt.Errorf("employee import: insert the batch: %w", err)
			}
		}
		records, err := json.Marshal(stagedRecords(batch.ID, staged))
		if err != nil {
			return fmt.Errorf("employee import: encode the rows: %w", err)
		}
		if err := q.InsertImportRows(ctx, records); err != nil {
			return fmt.Errorf("employee import: insert the rows: %w", err)
		}
		// BR25 r11: the company set of the batch, in the transaction of the rows. It outlives the rows (BR36).
		if err := q.InsertImportBatchCompanies(ctx, store.InsertImportBatchCompaniesParams{
			BatchID: batch.ID, CompanyIds: stagedCompanyIDs(staged),
		}); err != nil {
			return fmt.Errorf("employee import: insert the company set: %w", err)
		}
		// BR41: the batch id and the counts only; no cell value, no email.
		description := fmt.Sprintf("Impor karyawan batch %s diunggah: %d baris, %d siap, %d duplikat, %d galat",
			batch.ID, summary.total, summary.ready, summary.duplicate, summary.errored)
		if err := s.activity.LogTx(ctx, tx, activity.Create, description); err != nil {
			return err
		}
		out = stagedResponse(batch, params, summary, staged, lk, expiryDays)
		return nil
	})
	return out, err
}

// stagedCompanyIDs is the distinct set of the companies that the rows resolved to, in id order. A row with an
// unknown or out-of-scope code has no company id and adds none.
func stagedCompanyIDs(rows []*stagedRow) []string {
	seen := map[string]bool{}
	ids := []string{}
	for _, r := range rows {
		if r.companyID != "" && !seen[r.companyID] {
			seen[r.companyID] = true
			ids = append(ids, r.companyID)
		}
	}
	slices.Sort(ids)
	return ids
}

// newBatchReference makes the label IMP- plus 8 random upper-case hex digits (data.md).
func newBatchReference() (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("employee import: make a batch reference: %w", err)
	}
	return "IMP-" + strings.ToUpper(hex.EncodeToString(b[:])), nil
}

// stagedContentHash is the content hash of the rows as the staging stores them (api.md). The publish recomputes it
// from the stored rows with the same tuples, so an unchanged batch gives the same text.
func stagedContentHash(rows []*stagedRow) string {
	tuples := make([][]any, len(rows))
	for i, r := range rows {
		tuple := make([]any, 0, len(r.cells)+1)
		tuple = append(tuple, r.number)
		for _, c := range r.cells {
			if c == "" {
				tuple = append(tuple, nil)
			} else {
				tuple = append(tuple, c)
			}
		}
		tuples[i] = tuple
	}
	return importContentHash(tuples)
}

// importSummary holds the counters of a batch, derived from the rows (data.md).
type importSummary struct {
	total, ready, duplicate, warning, errored int32
	resign, fileNumber, autoNumber            int32
	newPositions, newJabatan                  int32
	newObjects                                []contract.ResponseEmployeeImportNewObject
}

func summarizeStaged(rows []*stagedRow) importSummary {
	s := importSummary{total: int32(len(rows))} //nolint:gosec // the row count is at most max_rows (2000)
	positions, jabatan := map[string]bool{}, map[string]bool{}
	objects := map[string]*contract.ResponseEmployeeImportNewObject{}
	object := func(kind contract.EmployeeImportNewObjectKind, r *stagedRow) {
		key := string(kind) + "|" + r.divisionID + "|" + r.positionKey
		if o, ok := objects[key]; ok {
			o.RowCount++
			return
		}
		objects[key] = &contract.ResponseEmployeeImportNewObject{Kind: kind, Name: r.position, DivisionName: r.divisionName, RowCount: 1}
	}
	for _, r := range rows {
		switch r.state {
		case contract.EmployeeImportRowStateDUPLICATE:
			s.duplicate++
		case contract.EmployeeImportRowStateERROR:
			s.errored++
		default:
			s.ready++
			if r.hasWarning() {
				s.warning++
			}
			if r.isResigned {
				s.resign++
			}
			if r.numberValue != "" {
				s.fileNumber++
			} else {
				s.autoNumber++
			}
			if r.createsPosition {
				positions[r.positionKey] = true
				object(contract.EmployeeImportNewObjectKindPOSITION, r)
			}
			if r.createsJabatan {
				jabatan[r.divisionID+"|"+r.positionKey] = true
				object(contract.EmployeeImportNewObjectKindJABATAN, r)
			}
		}
	}
	s.newPositions, s.newJabatan = int32(len(positions)), int32(len(jabatan)) //nolint:gosec // at most one per row
	for _, o := range objects {
		s.newObjects = append(s.newObjects, *o)
	}
	slices.SortFunc(s.newObjects, func(a, b contract.ResponseEmployeeImportNewObject) int {
		return strings.Compare(string(a.Kind)+"|"+a.Name+"|"+a.DivisionName, string(b.Kind)+"|"+b.Name+"|"+b.DivisionName)
	})
	return s
}

// dbColumn is the column of employee_import_rows that holds a raw cell. Two names differ from the file header.
func dbColumn(key contract.EmployeeImportColumn) string {
	switch key {
	case contract.EmployeeImportColumnDivision:
		return "division_name"
	case contract.EmployeeImportColumnPosition:
		return "position_name"
	}
	return string(key)
}

// importIssueRecord is one element of the `issues` column (data.md): never a cell value.
type importIssueRecord struct {
	Severity contract.EmployeeImportIssueSeverity `json:"severity"`
	Column   contract.EmployeeImportColumn        `json:"column"`
	Code     contract.EmployeeImportIssueCode     `json:"code"`
}

// stagedRecords builds the JSON array of InsertImportRows: one object per row, the keys are the column names.
// An empty cell and an empty derived value are left out, so they become null.
func stagedRecords(batchID string, rows []*stagedRow) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, r := range rows {
		rec := map[string]any{
			"id": uuid.NewString(), "batch_id": batchID, "row_number": r.number, "state": string(r.state),
			"has_warning": r.hasWarning(), "creates_position": r.createsPosition, "creates_jabatan": r.createsJabatan,
			"is_resigned": r.isResigned,
		}
		issues := make([]importIssueRecord, len(r.issues))
		for j, issue := range r.issues {
			issues[j] = importIssueRecord(issue)
		}
		rec["issues"] = issues
		for j, column := range importColumns {
			if r.cells[j] != "" {
				rec[dbColumn(column.Key)] = r.cells[j]
			}
		}
		set := func(key, value string) {
			if value != "" {
				rec[key] = value
			}
		}
		set("full_name_tidy", r.tidy.FullName)
		set("preferred_name_tidy", r.tidy.PreferredName)
		set("birth_place_tidy", r.tidy.BirthPlace)
		set("position_tidy", r.tidy.Position)
		set("gender_value", r.tidy.Gender)
		set("religion_value", r.tidy.Religion)
		set("marital_status_value", r.tidy.MaritalStatus)
		set("blood_type_value", r.tidy.BloodType)
		set("employee_number_value", r.numberValue)
		set("company_id", r.companyID)
		set("division_id", r.divisionID)
		set("position_id", r.positionID)
		set("location_id", r.locationID)
		set("employee_type_id", r.typeID)
		set("work_arrangement_id", r.arrangementID)
		set("manager_id", r.managerID)
		out[i] = rec
	}
	return out
}

// stagedResponse is the summary that the upload answers (api.md).
func stagedResponse(batch store.InsertImportBatchRow, p store.InsertImportBatchParams, sum importSummary,
	rows []*stagedRow, lk *importLookups, expiryDays int) contract.ResponseEmployeeImportBatch {

	companies := map[string]contract.EmployeeCompanyRef{}
	for _, r := range rows {
		if r.companyID == "" {
			continue
		}
		for _, c := range lk.companies {
			if c.ID == r.companyID {
				companies[c.ID] = contract.EmployeeCompanyRef{Id: c.ID, Code: c.Code, Name: c.Name}
			}
		}
	}
	refs := make([]contract.EmployeeCompanyRef, 0, len(companies))
	for _, c := range companies {
		refs = append(refs, c)
	}
	slices.SortFunc(refs, func(a, b contract.EmployeeCompanyRef) int { return strings.Compare(a.Code, b.Code) })

	source := contract.EmployeeImportSource(p.SourceFormat)
	newPositions, newJabatan, expiry := int(sum.newPositions), int(sum.newJabatan), expiryDays
	newObjects := sum.newObjects
	if newObjects == nil {
		newObjects = []contract.ResponseEmployeeImportNewObject{}
	}
	return contract.ResponseEmployeeImportBatch{
		Id: batch.ID, Reference: p.Reference, Status: contract.EmployeeImportStatusSTAGED, UploaderName: p.UploaderName,
		TemplateVersion: int(p.TemplateVersion), SourceFormat: &source, ContentHash: p.ContentHash,
		TotalRows: int(sum.total), ReadyRows: int(sum.ready), DuplicateRows: int(sum.duplicate), WarningRows: int(sum.warning),
		ErrorRows: int(sum.errored), ResignCount: int(sum.resign), FileNumberCount: int(sum.fileNumber),
		AutoNumberCount: int(sum.autoNumber), NewPositionCount: &newPositions, NewJabatanCount: &newJabatan,
		NewObjects: &newObjects, ExpiryDays: &expiry, Companies: refs, UploadedByMe: true,
		CreatedAt: jsontime.Time(batch.CreatedAt.Time), UpdatedAt: jsontime.Time(batch.UpdatedAt.Time),
	}
}
