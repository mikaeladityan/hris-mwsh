package employee

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// importLimits are the hard limits of the publish transaction (flow.md rule 7). They are fixed safety limits, not
// business values (plan N10). A test shortens them through the worker.
type importLimits struct {
	lockTimeout, statementTimeout time.Duration
}

var defaultImportLimits = importLimits{lockTimeout: 10 * time.Second, statementTimeout: 30 * time.Second}

// errImportBatchGone means that the batch row of the job does not exist. A retry cannot fix it.
var errImportBatchGone = errors.New("employee import: the batch does not exist")

// importContentHash is the content hash of the staged rows (api.md): the SHA-256 of the JSON of the tuples
// [row number, every raw cell as a JSON string or null], one tuple per row in row order, cells in the order of
// the spec enum EmployeeImportColumn. The staging stores it; the publish recomputes it and compares (BR31, BR33).
func importContentHash(rows []store.ListImportRowCellsRow) string {
	tuples := make([][]any, 0, len(rows))
	for _, r := range rows {
		tuples = append(tuples, []any{
			r.RowNumber,
			cell(r.CompanyCode), cell(r.FullName), cell(r.PreferredName), cell(r.Email), cell(r.JoinDate),
			cell(r.BirthDate), cell(r.Gender), cell(r.Phone), cell(r.PersonalEmail), cell(r.DivisionName),
			cell(r.PositionName), cell(r.LocationCode), cell(r.EmployeeType), cell(r.WorkArrangement), cell(r.ManagerNumber),
		})
	}
	raw, err := json.Marshal(tuples)
	if err != nil {
		// Strings, nulls, and numbers always marshal.
		panic(fmt.Sprintf("employee import: marshal the hash tuples: %v", err))
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// cell is one raw cell for the hash: a string, or nil for an empty cell.
func cell(t pgtype.Text) any {
	if !t.Valid {
		return nil
	}
	return t.String
}

// publishImportBatch is the publish of flow.md → Submit, approve, and publish sequence, rules 1 to 5, 7, 10, 11.
// One transaction holds every row of the batch: any error rolls all of it back, so no employee, account, or
// counter change stays (BR32). It returns nil when there is nothing to do (the batch is not APPROVED any more,
// the second run of AC74). It returns an *importFailure for a business failure and any other error for a
// system error; the worker decides what each means.
//
// Lock order (D14, N2): step 0 the batch row, step 2 the company lock of each company with a manager row in
// ascending id, then the locks of createRecords: step 5 RBAC_GRANT on the first row, step 6 the counter rows.
func (s *Service) publishImportBatch(ctx context.Context, batchID string, limits importLimits) error {
	// A cheap read before the transaction: a batch that is not APPROVED needs no hash and no transaction.
	head, err := store.New(s.pool).GetImportBatch(ctx, batchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errImportBatchGone
	}
	if err != nil {
		return fmt.Errorf("employee import: read batch: %w", err)
	}
	if head.Status != store.EmployeeImportStatusAPPROVED {
		return nil
	}
	if s.defaultPassword == "" {
		return errors.New("employee import: no default password is configured")
	}
	// One hash per job, before the transaction: the same string goes to every new account (rule 3, S25).
	passwordHash, err := auth.HashPassword(s.defaultPassword)
	if err != nil {
		return fmt.Errorf("employee import: hash default password: %w", err)
	}

	return s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if err := q.SetImportTimeouts(ctx, store.SetImportTimeoutsParams{
			LockTimeout:      fmt.Sprintf("%dms", limits.lockTimeout.Milliseconds()),
			StatementTimeout: fmt.Sprintf("%dms", limits.statementTimeout.Milliseconds()),
		}); err != nil {
			return fmt.Errorf("employee import: set timeouts: %w", err)
		}
		batch, err := q.LockImportBatch(ctx, batchID) // step 0
		if err != nil {
			return fmt.Errorf("employee import: lock batch: %w", err)
		}
		if batch.Status != store.EmployeeImportStatusAPPROVED {
			return nil // another run finished it while this one waited
		}
		moved, err := q.TransitionImportBatch(ctx, store.TransitionImportBatchParams{
			ID: batchID, FromStatus: store.EmployeeImportStatusAPPROVED, ToStatus: store.EmployeeImportStatusPUBLISHING,
		})
		if err != nil {
			return fmt.Errorf("employee import: start publishing: %w", err)
		}
		if moved == 0 {
			return nil
		}

		uploader, err := s.recheckImportBatch(ctx, tx, q, batch)
		if err != nil {
			return err
		}
		rows, err := q.ListImportRowsForPublish(ctx, batchID)
		if err != nil {
			return fmt.Errorf("employee import: list rows: %w", err)
		}
		if err := s.recheckImportRows(ctx, tx, q, uploader, rows); err != nil {
			return err
		}

		created, err := s.createImportRows(auth.WithUser(ctx, uploader), tx, q, uploader, rows, passwordHash)
		if err != nil {
			return err
		}

		done, err := q.TransitionImportBatch(ctx, store.TransitionImportBatchParams{
			ID: batchID, FromStatus: store.EmployeeImportStatusPUBLISHING, ToStatus: store.EmployeeImportStatusPUBLISHED,
			CreatedCount: pgtype.Int4{Int32: int32(created), Valid: true},
		})
		if err != nil {
			return fmt.Errorf("employee import: finish publishing: %w", err)
		}
		if done == 0 {
			return errors.New("employee import: the batch left PUBLISHING inside its own lock")
		}
		// BR41: the batch id and the counts only; no cell value and no email.
		description := fmt.Sprintf("Impor karyawan batch %s diterbitkan: %d karyawan dibuat, %d baris duplikat dilewati",
			batchID, created, batch.DuplicateRows)
		return s.activity.LogAsTx(ctx, tx, uploader.Email, "", activity.Create, description)
	})
}

// recheckImportBatch runs the checks of BR33 that belong to the batch and the uploader, before the first write:
// the row limit, the content hash, and the uploader (account, import key). It returns the uploader as the
// request user of the create function, read fresh from Postgres.
func (s *Service) recheckImportBatch(ctx context.Context, tx pgx.Tx, q *store.Queries, batch store.LockImportBatchRow) (auth.User, error) {
	maxRows, err := s.hr.ImportMaxRows(ctx, tx, s.businessDate())
	if err != nil {
		return auth.User{}, fmt.Errorf("employee import: read the row limit: %w", err)
	}
	if int(batch.TotalRows) > maxRows {
		return auth.User{}, batchFailure(contract.EmployeeImportFailureROWLIMIT)
	}

	cells, err := q.ListImportRowCells(ctx, batch.ID)
	if err != nil {
		return auth.User{}, fmt.Errorf("employee import: read the row cells: %w", err)
	}
	if hash := importContentHash(cells); !batch.ApprovedContentHash.Valid || hash != batch.ApprovedContentHash.String || hash != batch.ContentHash {
		return auth.User{}, batchFailure(contract.EmployeeImportFailureCONTENTCHANGED)
	}

	access, err := q.GetImportUploaderAccess(ctx, batch.UploaderAccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, batchFailure(contract.EmployeeImportFailureUPLOADERUNAVAILABLE)
	}
	if err != nil {
		return auth.User{}, fmt.Errorf("employee import: read the uploader: %w", err)
	}
	uploader := auth.User{ID: access.ID, Email: access.Email, Perms: access.Permissions, IsSystem: access.PositionIsSystem}
	if access.Status != "ACTIVE" || !rbac.HasPerm(uploader, rbac.EmployeeImport) {
		return auth.User{}, batchFailure(contract.EmployeeImportFailureUPLOADERUNAVAILABLE)
	}
	return uploader, nil
}

// recheckImportRows runs the checks of BR33 that need the rows, still before the first write: the company scope
// of the uploader and one batched read of the login emails that an account took after the preview. The master
// data of a row, its required fields, and the Jabatan are checked by createRecords on that row.
func (s *Service) recheckImportRows(ctx context.Context, tx pgx.Tx, q *store.Queries, uploader auth.User, rows []store.ListImportRowsForPublishRow) error {
	scope, err := rbac.CompanyScope(ctx, tx, uploader)
	if err != nil {
		return err
	}
	emails := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.CompanyID.Valid && !scope.Allows(r.CompanyID.String) {
			return batchFailure(contract.EmployeeImportFailureSCOPELOST)
		}
		if r.Email.Valid {
			emails = append(emails, strings.ToLower(r.Email.String))
		}
	}
	taken, err := q.ListTakenAccountEmails(ctx, emails)
	if err != nil {
		return fmt.Errorf("employee import: read taken emails: %w", err)
	}
	if len(taken) == 0 {
		return nil
	}
	first := 0
	for _, r := range rows {
		if r.Email.Valid && slices.Contains(taken, strings.ToLower(r.Email.String)) && (first == 0 || int(r.RowNumber) < first) {
			first = int(r.RowNumber)
		}
	}
	return &importFailure{code: contract.EmployeeImportFailureEMAILTAKEN, rowNumber: first}
}

// createImportRows calls the one create function for every READY row in the order (company_id, row_number) and
// records the new employee on the row. It returns the number of employees. ctx carries the uploader, as the
// request user of the form does (BR8, rule 2).
func (s *Service) createImportRows(ctx context.Context, tx pgx.Tx, q *store.Queries, uploader auth.User,
	rows []store.ListImportRowsForPublishRow, passwordHash string) (int, error) {

	// Step 2: the company lock of each company with a manager row, in ascending id. The rows are ordered by company.
	var locked string
	for _, r := range rows {
		if r.ManagerID.Valid && r.CompanyID.Valid && r.CompanyID.String != locked {
			if err := placement.LockCompany(ctx, tx, r.CompanyID.String); err != nil {
				return 0, err
			}
			locked = r.CompanyID.String
		}
	}

	for _, r := range rows {
		in, err := importCreateRequest(r)
		if err != nil {
			return 0, &importFailure{code: contract.EmployeeImportFailureROWINVALID, rowNumber: int(r.RowNumber), cause: err}
		}
		id, err := s.createRecords(ctx, tx, q, uploader, in, createExtras{}, strings.TrimSpace(in.FullName), passwordHash)
		if err != nil {
			if failure, ok := rowFailure(int(r.RowNumber), err); ok {
				return 0, failure
			}
			return 0, err
		}
		n, err := q.SetImportRowEmployee(ctx, store.SetImportRowEmployeeParams{ID: r.ID, EmployeeID: pgtype.Text{String: id, Valid: true}})
		if err != nil {
			return 0, fmt.Errorf("employee import: record the employee of a row: %w", err)
		}
		if n != 1 {
			return 0, errors.New("employee import: a row already has an employee")
		}
	}
	return len(rows), nil
}

// importCreateRequest turns a staged READY row into the request of the create function. A cell that no longer
// parses is a row failure. The error text holds no cell value.
func importCreateRequest(r store.ListImportRowsForPublishRow) (contract.RequestEmployeeCreate, error) {
	joinDate, err := time.Parse(time.DateOnly, r.JoinDate.String)
	if err != nil || !r.JoinDate.Valid {
		return contract.RequestEmployeeCreate{}, errors.New("the join date is not a date")
	}
	email := openapi_types.Email(strings.ToLower(r.Email.String))
	in := contract.RequestEmployeeCreate{
		CompanyId: r.CompanyID.String, DivisionId: r.DivisionID.String, PositionId: r.PositionID.String,
		LocationId: r.LocationID.String, EmployeeTypeId: r.EmployeeTypeID.String, WorkArrangementId: r.WorkArrangementID.String,
		Email: &email, FullName: r.FullName.String,
		JoinDate: openapi_types.Date{Time: joinDate},
	}
	if r.PreferredName.Valid {
		in.PreferredName = &r.PreferredName.String
	}
	if r.Phone.Valid {
		in.Phone = &r.Phone.String
	}
	if r.PersonalEmail.Valid {
		email := openapi_types.Email(r.PersonalEmail.String)
		in.PersonalEmail = &email
	}
	if r.ManagerID.Valid {
		in.ManagerId = &r.ManagerID.String
	}
	if r.BirthDate.Valid {
		birth, err := time.Parse(time.DateOnly, r.BirthDate.String)
		if err != nil {
			return contract.RequestEmployeeCreate{}, errors.New("the birth date is not a date")
		}
		in.BirthDate = &openapi_types.Date{Time: birth}
	}
	if r.Gender.Valid {
		gender := contract.Gender(strings.ToUpper(r.Gender.String))
		if !gender.Valid() {
			return contract.RequestEmployeeCreate{}, errors.New("the gender is not a known value")
		}
		in.Gender = &gender
	}
	return in, nil
}

// failImportBatch marks a batch FAILED in its own transaction, after the publish transaction rolled back, so the
// batch never stays in PUBLISHING (rule 10, J10). The publish transaction rolled back, so the state is APPROVED
// again. The write has its own short context: the job context may be over (a job timeout).
func (s *Service) failImportBatch(ctx context.Context, batchID string, failure *importFailure) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	return s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		batch, err := q.LockImportBatch(ctx, batchID) // step 0
		if err != nil {
			return fmt.Errorf("employee import: lock batch to fail it: %w", err)
		}
		if batch.Status != store.EmployeeImportStatusAPPROVED && batch.Status != store.EmployeeImportStatusPUBLISHING {
			return nil // already final
		}
		params := store.TransitionImportBatchParams{
			ID: batchID, FromStatus: batch.Status, ToStatus: store.EmployeeImportStatusFAILED,
			FailedCode: pgtype.Text{String: string(failure.code), Valid: true},
		}
		if failure.rowNumber > 0 {
			params.FailedRowNumber = pgtype.Int4{Int32: int32(failure.rowNumber), Valid: true}
		}
		if _, err := q.TransitionImportBatch(ctx, params); err != nil {
			return fmt.Errorf("employee import: mark the batch failed: %w", err)
		}
		actor := systemActorEmail
		if access, err := q.GetImportUploaderAccess(ctx, batch.UploaderAccountID); err == nil {
			actor = access.Email
		}
		// BR41: the batch id, the fixed code, and the row number; no cell value and no email.
		description := fmt.Sprintf("Impor karyawan batch %s gagal: %s", batchID, failure.code)
		if failure.rowNumber > 0 {
			description += fmt.Sprintf(" pada baris %d", failure.rowNumber)
		}
		return s.activity.LogAsTx(ctx, tx, actor, "", activity.Update, description)
	})
}
