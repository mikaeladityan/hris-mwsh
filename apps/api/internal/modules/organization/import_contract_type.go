package organization

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The run record of a contract type import (platform import_runs).
const (
	importModule = "organization"
	importType   = "contract-types"
)

// importMaxFileBytes is the fixed file size limit of the platform (settings BR43, S06). The row cap is the Settings
// parameter master_data.import.max_rows.
const importMaxFileBytes int64 = 5 << 20

// importChunkSize is the most rows one job transaction writes (settings BR51).
const importChunkSize = 500

// importSampleRowCount is the most valid rows that the review shows (platform BR8).
const importSampleRowCount = 10

// Import modes (settings BR45).
const (
	importModeSkip   = "skip"
	importModeUpdate = "update"
)

// Row issue codes of the contract type import. The web maps each to a fixed Indonesian text (platform BR8).
const (
	importCodeRequired        = "REQUIRED"
	importCodeTooLong         = "TOO_LONG"
	importCodeInvalidCategory = "INVALID_CATEGORY"
	importCodeInvalidMonths   = "INVALID_MONTHS"
	importCodeDuplicateKey    = "DUPLICATE_KEY"
	importCodeKeyExists       = "KEY_EXISTS"
	// importCodeInUse is the row error with the meaning of the manual 409 CONTRACT_TYPE_IN_USE (BR29).
	importCodeInUse = codeContractTypeInUse
)

// importNameMax is the CHECK of contract_types.name (BR16).
const importNameMax = 100

// categoryAliases maps the cell text, in lower case, to the stored category (BR28). The three texts of the screen and
// the three codes are accepted.
var categoryAliases = map[string]string{
	"tetap": "PERMANENT", "permanent": "PERMANENT",
	"berbatas waktu": "FIXED_TERM", "fixed_term": "FIXED_TERM",
	"lainnya": "OTHER", "other": "OTHER",
}

// importSpec is the one ordered column list that the validator and the template read (BR44).
var importSpec = csvimport.Spec{Required: []string{"name", "category"}, Optional: []string{"default_months"}, SignedColumns: []string{"default_months"}}

// importRow is one valid row as the run stores it. The category is already the stored code.
type importRow struct {
	Row   int               `json:"row"`
	Cells map[string]string `json:"cells"`
	// New is true when the preview saw the name as new. The job then only inserts the row, in both modes, so a name
	// that another writer made after the preview counts as `skipped` (settings BR51). A run made before this field has
	// no mark: the job then decides from the stored rows, as it did.
	New *bool `json:"new,omitempty"`
}

// plannedNew reports that the preview saw the name of the row as new.
func (r importRow) plannedNew() bool { return r.New != nil && *r.New }

// importResult is the running result of a job: the contract body of a finished run, so a retry can go on from the
// counters that the chunks done saved (SavePartialTx).
type importResult = contract.ResponseOrganizationImportRunResult

// WithJobs gives the service the River client that execute uses to insert the import job (J02). A process that
// never executes an import needs none.
func (s *Service) WithJobs(client *river.Client[pgx.Tx]) *Service {
	s.jobs = client
	return s
}

// ImportTemplateFile is the template of the import: the file name, the header row, and one `#CONTOH` row (BR44).
type ImportTemplateFile struct {
	Filename string
	Headers  []string
	Notes    [][]string
}

// ContractTypeImportTemplate returns the template content. The handler sends it with csvimport.ServeTemplate. It
// writes no activity line.
func (s *Service) ContractTypeImportTemplate(ctx context.Context) (ImportTemplateFile, error) {
	if _, err := requestUser(ctx); err != nil {
		return ImportTemplateFile{}, err
	}
	return ImportTemplateFile{
		Filename: "templat-jenis-kontrak.csv",
		Headers:  append(append([]string{}, importSpec.Required...), importSpec.Optional...),
		Notes:    [][]string{{"#CONTOH", "Berbatas waktu", "12"}},
	}, nil
}

// ContractTypeImportRules returns what the handler needs to read the upload: the column spec and the limits (settings
// BR43). The handler calls csvimport.ReadUpload and maps a *csvimport.FileError with its AppError method, so the
// service stays free of net/http (routes → handler → service → store).
func (s *Service) ContractTypeImportRules(ctx context.Context) (csvimport.Spec, csvimport.Limits, error) {
	if _, err := requestUser(ctx); err != nil {
		return csvimport.Spec{}, csvimport.Limits{}, err
	}
	now := s.now().In(s.zone)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	got, err := platformsettings.NewReader().Resolve(ctx, s.pool, hrsettings.KeyMasterDataImportMaxRows, platformsettings.Subject{}, today)
	if err != nil {
		return csvimport.Spec{}, csvimport.Limits{}, fmt.Errorf("read %s: %w", hrsettings.KeyMasterDataImportMaxRows, err)
	}
	var maxRows int
	if err := json.Unmarshal(got.Value, &maxRows); err != nil {
		return csvimport.Spec{}, csvimport.Limits{}, fmt.Errorf("read %s: %w", hrsettings.KeyMasterDataImportMaxRows, err)
	}
	return importSpec, csvimport.Limits{MaxBytes: importMaxFileBytes, MaxRows: maxRows}, nil
}

// importReview is the outcome of the row checks.
type importReview struct {
	issues  *csvimport.Issues
	valid   []importRow
	actions struct{ create, update, skip int }
}

// PreviewContractTypeImport is the review step (BR27 to BR29). It checks every row of the table that the handler read,
// reads the existing types with one query (D09), and stores a run in the state `previewed` with the valid rows as
// payload. It writes no contract type and no activity line.
func (s *Service) PreviewContractTypeImport(ctx context.Context, t *csvimport.Table) (contract.ResponseOrganizationImportPreview, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseOrganizationImportPreview{}, err
	}
	existing, err := readExistingTypes(ctx, store.New(s.pool).ImportContractTypesByName, t)
	if err != nil {
		return contract.ResponseOrganizationImportPreview{}, err
	}
	rv := checkImportRows(t, existing)

	id := importrun.NewID()
	out := contract.ResponseOrganizationImportPreview{
		ErrorRows: rv.issues.ErrorRows(), Headers: t.Headers, ImportId: id, Issues: importrun.IssuesOf(rv.issues),
		IssuesTotal: rv.issues.Total(), SampleRows: sampleOf(rv.valid), TotalRows: len(t.Rows),
		ValidRows: len(rv.valid), WarningRows: rv.issues.WarningRows(),
	}
	out.Actions.Create, out.Actions.Update, out.Actions.Skip = rv.actions.create, rv.actions.update, rv.actions.skip

	var payload json.RawMessage
	if len(rv.valid) > 0 {
		if payload, err = json.Marshal(rv.valid); err != nil {
			return out, fmt.Errorf("marshal import payload: %w", err)
		}
	}
	preview, err := json.Marshal(out)
	if err != nil {
		return out, fmt.Errorf("marshal import preview: %w", err)
	}
	run, err := importrun.NewStore(s.pool).WithClock(s.now).Create(ctx, s.pool, importrun.CreateParams{
		ID: id, Scope: importrun.Scope{Module: importModule, ImportType: importType, OwnerAccountID: user.ID},
		TotalRows: len(rv.valid), ChunkTotal: (len(rv.valid) + importChunkSize - 1) / importChunkSize,
		Preview: preview, Payload: payload,
	})
	if err != nil {
		return out, fmt.Errorf("create import run: %w", err)
	}
	out.ExpiresAt = jsontime.Time(run.ExpiresAt)
	return out, nil
}

// lower is the key form of a name: lower case, as the unique index lower(name) reads it (BR27).
func lower(name string) string { return strings.ToLower(name) }

// typeFacts is what a check needs of a stored type.
type typeFacts struct {
	category string
	used     bool
}

// readExistingTypes reads the stored types of the names in the file with one query (D09). The map key is the lower-case
// trimmed name (BR27).
func readExistingTypes(ctx context.Context, read func(context.Context, []string) ([]store.ImportContractTypesByNameRow, error), t *csvimport.Table) (map[string]typeFacts, error) {
	names := make([]string, 0, len(t.Rows))
	i := t.Col("name")
	for _, row := range t.Rows {
		if i >= 0 && i < len(row.Cells) && row.Cells[i] != "" {
			names = append(names, strings.ToLower(row.Cells[i]))
		}
	}
	rows, err := read(ctx, names)
	if err != nil {
		return nil, fmt.Errorf("read contract types: %w", err)
	}
	out := make(map[string]typeFacts, len(rows))
	for _, r := range rows {
		out[r.Key] = typeFacts{category: r.Category, used: r.Used}
	}
	return out, nil
}

// checkImportRows validates every row. A key that exists is a WARNING and the row stays valid, unless it would change
// the category of a type that a contract uses: that row is an error (BR29, AC47). The checks put no cell text in an
// issue.
func checkImportRows(t *csvimport.Table, existing map[string]typeFacts) importReview {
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
		fail := func(column, code string, params map[string]string) {
			rv.issues.Add(csvimport.Issue{Row: row.Number, Column: column, Code: code, Severity: csvimport.SeverityError, Params: params})
		}

		key := checkName(cells["name"], fail)
		category := checkCategory(cells["category"], fail)
		checkMonths(cells["default_months"], fail)
		cells["category"] = category // the payload holds the stored code
		if key != "" {
			if first, dup := firstRowOf[key]; dup {
				fail("name", importCodeDuplicateKey, map[string]string{"first_row": strconv.Itoa(first)})
			} else {
				firstRowOf[key] = row.Number
			}
		}
		facts, exists := existing[key]
		if exists && category != "" && facts.used && facts.category != category {
			fail("category", importCodeInUse, nil)
		}
		if rv.issues.ErrorRows() != before {
			continue
		}
		isNew := !exists
		if exists {
			rv.issues.Add(csvimport.Issue{Row: row.Number, Column: "name", Code: importCodeKeyExists, Severity: csvimport.SeverityWarning})
			rv.actions.update++
			rv.actions.skip++
		} else {
			rv.actions.create++
		}
		rv.valid = append(rv.valid, importRow{Row: row.Number, Cells: cells, New: &isNew})
	}
	return rv
}

// checkName applies the name rule of the manual create (BR16, BR27) and returns the key, or "" when the name is bad.
func checkName(name string, fail func(column, code string, params map[string]string)) string {
	switch {
	case name == "":
		fail("name", importCodeRequired, nil)
	case utf8.RuneCountInString(name) > importNameMax:
		fail("name", importCodeTooLong, map[string]string{"max": strconv.Itoa(importNameMax)})
	default:
		return strings.ToLower(name)
	}
	return ""
}

// checkCategory maps the cell to the stored code (BR28), or "" with an error.
func checkCategory(cell string, fail func(column, code string, params map[string]string)) string {
	if cell == "" {
		fail("category", importCodeRequired, nil)
		return ""
	}
	code, ok := categoryAliases[strings.ToLower(cell)]
	if !ok {
		fail("category", importCodeInvalidCategory, nil)
		return ""
	}
	return code
}

// checkMonths applies the CHECK of the table: an integer from 1 to 1200. An empty cell is valid: a create stores NULL
// and an update keeps the stored value (BR29).
func checkMonths(cell string, fail func(column, code string, params map[string]string)) {
	if cell == "" {
		return
	}
	n, err := strconv.Atoi(cell)
	if err != nil || n < 1 || n > maxDefaultMonths {
		fail("default_months", importCodeInvalidMonths, map[string]string{"max": strconv.Itoa(maxDefaultMonths)})
	}
}

func sampleOf(valid []importRow) []contract.ImportSampleRow {
	n := min(len(valid), importSampleRowCount)
	out := make([]contract.ImportSampleRow, 0, n)
	for _, r := range valid[:n] {
		out = append(out, contract.ImportSampleRow{Cells: r.Cells, RowNumber: r.Row})
	}
	return out
}

// ExecuteContractTypeImport starts the job of a reviewed import (settings BR59). `Enqueue`, the job insert, and the
// activity line commit in one transaction; a failed step rolls the whole back and leaves the run `previewed`
// (settings BR52).
func (s *Service) ExecuteContractTypeImport(ctx context.Context, importID, mode string) (contract.ImportEnqueued, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ImportEnqueued{}, err
	}
	if mode == "" {
		mode = importModeSkip
	}
	if mode != importModeSkip && mode != importModeUpdate {
		return contract.ImportEnqueued{}, httpx.Validation("Mode impor tidak dikenal", nil)
	}
	if s.jobs == nil {
		return contract.ImportEnqueued{}, errors.New("organization: execute import: no job client")
	}
	scope := importrun.Scope{Module: importModule, ImportType: importType, OwnerAccountID: user.ID}
	var out contract.ImportEnqueued
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		run, err := importrun.NewStore(s.pool).WithClock(s.now).Enqueue(ctx, tx, scope, importID, mode)
		if err != nil {
			return importrun.EnqueueError(err)
		}
		actor, target := importrun.ActorEmails(user)
		args := ContractTypeImportArgs{ImportID: run.ID, ActorID: user.ID, ActorEmail: actor, TargetEmail: target}
		if _, err := s.jobs.InsertTx(ctx, tx, args, nil); err != nil {
			return fmt.Errorf("insert import job: %w", err)
		}
		out = contract.ImportEnqueued{ImportId: run.ID, State: contract.ImportRunState(run.State)}
		// The line holds the mode and the row count, never a cell value (settings BR55).
		return s.activity.LogTx(ctx, tx, activity.Create, fmt.Sprintf("Impor jenis kontrak dimulai: mode %s, %d baris valid", mode, run.TotalRows))
	})
	return out, err
}

// ContractTypeImportStatus reads the progress and the result for the uploader (settings BR54). Another account, an
// unknown id, and a run that is still `previewed` answer 404. The counters of an unfinished run are not a result.
func (s *Service) ContractTypeImportStatus(ctx context.Context, importID string) (contract.ResponseOrganizationImportStatus, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseOrganizationImportStatus{}, err
	}
	scope := importrun.Scope{Module: importModule, ImportType: importType, OwnerAccountID: user.ID}
	run, err := importrun.NewStore(s.pool).GetStatus(ctx, s.pool, scope, importID)
	if errors.Is(err, importrun.ErrNotFound) || (err == nil && run.State == importrun.StatePreviewed) {
		return contract.ResponseOrganizationImportStatus{}, importrun.EnqueueError(importrun.ErrNotFound)
	}
	if err != nil {
		return contract.ResponseOrganizationImportStatus{}, fmt.Errorf("read import status: %w", err)
	}
	out := contract.ResponseOrganizationImportStatus{
		ImportId: run.ID, Progress: run.Progress, State: contract.ImportRunState(run.State), TotalRows: run.TotalRows,
	}
	if run.FailedCode != "" {
		code := run.FailedCode
		out.FailedCode = &code
	}
	if run.State == importrun.StateCompleted && len(run.Result) > 0 {
		var res importResult
		if err := json.Unmarshal(run.Result, &res); err != nil {
			return contract.ResponseOrganizationImportStatus{}, fmt.Errorf("decode import result: %w", err)
		}
		if res.Issues == nil {
			res.Issues = []contract.ImportRowIssue{}
		}
		out.Result = &res
	}
	return out, nil
}
