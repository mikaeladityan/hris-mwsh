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
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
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
	// BR53 (r2b): one random password for each account that can log in, hashed here, before BEGIN and in a bounded
	// pool, so the hash time is outside every lock. A retry after a rollback makes new passwords.
	pw, err := s.prepareImportPasswords(ctx, batchID)
	if err != nil {
		return err
	}
	defer pw.wipe()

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

		// Lock order (flow.md r2, N2): step 2 the company locks, step 4.1 and 4.2 inside the creation, step 5
		// RBAC_GRANT explicitly before the first row, step 6 the counter rows inside the creates.
		if err := lockImportCompanies(ctx, tx, rows); err != nil {
			return err
		}
		made, err := s.createImportPositions(ctx, tx, uploader, batchID, rows)
		if err != nil {
			return err
		}
		if err := accountadmin.LockRbacGrant(ctx, tx); err != nil {
			return err
		}
		created, err := s.createImportRows(auth.WithUser(ctx, uploader), tx, q, uploader, rows, pw)
		if err != nil {
			return err
		}
		// BR55: the credential file goes in as the last write, so a rollback leaves no file.
		if err := s.storeCredentials(ctx, q, batchID, pw); err != nil {
			return err
		}

		// Rule 12 (r2): the staged rows go at the end of the same transaction. After the commit the batch state
		// guards a rerun, because the rows are gone (AC105).
		if _, err := q.DeleteImportRowsOfBatch(ctx, batchID); err != nil {
			return fmt.Errorf("employee import: delete the staged rows: %w", err)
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
		description := fmt.Sprintf("Impor karyawan batch %s diterbitkan: %d karyawan dibuat, %d baris duplikat dilewati, %d posisi dan %d jabatan dibuat",
			batchID, created, batch.DuplicateRows, made.positions, made.jabatan)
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
	takenEmails, err := q.ListTakenAccountEmails(ctx, emails)
	if err != nil {
		return fmt.Errorf("employee import: read taken emails: %w", err)
	}
	// The file numbers that an employee took after the preview (BR33, AC107): one batched read, no query per row.
	numbers := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.EmployeeNumberValue.Valid {
			numbers = append(numbers, r.EmployeeNumberValue.String)
		}
	}
	takenNumbers, err := q.ListTakenEmployeeNumbers(ctx, numbers)
	if err != nil {
		return fmt.Errorf("employee import: read taken numbers: %w", err)
	}
	// The first failing row of the file names the failure (rows are in company order, so scan for the lowest number).
	var failure *importFailure
	for _, r := range rows {
		var code contract.EmployeeImportFailure
		switch {
		case r.Email.Valid && slices.Contains(takenEmails, strings.ToLower(r.Email.String)):
			code = contract.EmployeeImportFailureEMAILTAKEN
		case r.EmployeeNumberValue.Valid && slices.Contains(takenNumbers, r.EmployeeNumberValue.String):
			code = contract.EmployeeImportFailureNUMBERTAKEN
		default:
			continue
		}
		if failure == nil || int(r.RowNumber) < failure.rowNumber {
			failure = &importFailure{code: code, rowNumber: int(r.RowNumber)}
		}
	}
	if failure != nil {
		return failure
	}
	return nil
}

// createImportRows calls the one create function for every READY row in the order (company_id, row_number) and
// records the new employee on the row. It returns the number of employees. ctx carries the uploader, as the
// request user of the form does (BR8, rule 2).
func (s *Service) createImportRows(ctx context.Context, tx pgx.Tx, q *store.Queries, uploader auth.User,
	rows []store.ListImportRowsForPublishRow, pw *importPasswords) (int, error) {

	// The company locks (step 2) and the RBAC locks (steps 4.1 to 5) were taken by the caller.
	for _, r := range rows {
		in, extras, err := importCreateRequest(r)
		if err != nil {
			return 0, &importFailure{code: contract.EmployeeImportFailureROWINVALID, rowNumber: int(r.RowNumber), cause: err}
		}
		hash, err := pw.next(r.IsResigned)
		if err != nil {
			return 0, err
		}
		id, err := s.createRecords(ctx, tx, q, uploader, in, extras, strings.TrimSpace(in.FullName), hash)
		if err != nil {
			if failure, ok := rowFailure(int(r.RowNumber), err); ok {
				return 0, failure
			}
			return 0, err
		}
		if !r.IsResigned {
			pw.employeeIDs = append(pw.employeeIDs, id)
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

// importCreateRequest turns a staged READY row into the request of the create function and its import-only extras
// (file number, resign date, sensitive fields). A cell that no longer parses is a row failure. The error text holds
// no cell value. A row with no email gets the placeholder in the create function (BR43).
func importCreateRequest(r store.ListImportRowsForPublishRow) (contract.RequestEmployeeCreate, createExtras, error) {
	joinDate, err := time.Parse(time.DateOnly, r.JoinDate.String)
	if err != nil || !r.JoinDate.Valid {
		return contract.RequestEmployeeCreate{}, createExtras{}, errors.New("the join date is not a date")
	}
	in := contract.RequestEmployeeCreate{
		CompanyId: r.CompanyID.String, DivisionId: r.DivisionID.String, PositionId: r.PositionID.String,
		LocationId: r.LocationID.String, EmployeeTypeId: r.EmployeeTypeID.String, WorkArrangementId: r.WorkArrangementID.String,
		FullName: r.FullName.String,
		JoinDate: openapi_types.Date{Time: joinDate},
	}
	if r.Email.Valid {
		email := openapi_types.Email(strings.ToLower(r.Email.String))
		in.Email = &email
	}
	extras := createExtras{
		Number: r.EmployeeNumberValue.String, NIK: r.Nik.String, AddressIDCard: r.AddressIDCard.String,
		AddressResidential: r.AddressResidential.String, Grade: r.Grade.String, EmployeeClass: r.EmployeeClass.String,
		JobLevel: r.JobLevel.String,
	}
	if r.IsResigned {
		resign, err := time.Parse(time.DateOnly, r.ResignDate.String)
		if err != nil || !r.ResignDate.Valid {
			return contract.RequestEmployeeCreate{}, createExtras{}, errors.New("the resign date is not a date")
		}
		extras.ResignDate = &resign
	}
	if r.BirthPlace.Valid {
		in.BirthPlace = &r.BirthPlace.String
	}
	if r.ReligionValue.Valid {
		v := contract.Religion(r.ReligionValue.Religion)
		in.Religion = &v
	}
	if r.MaritalStatusValue.Valid {
		v := contract.MaritalStatus(r.MaritalStatusValue.MaritalStatus)
		in.MaritalStatus = &v
	}
	if r.BloodTypeValue.Valid {
		v := contract.BloodType(r.BloodTypeValue.BloodType)
		in.BloodType = &v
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
			return contract.RequestEmployeeCreate{}, createExtras{}, errors.New("the birth date is not a date")
		}
		in.BirthDate = &openapi_types.Date{Time: birth}
	}
	if r.Gender.Valid {
		gender := contract.Gender(strings.ToUpper(r.Gender.String))
		if !gender.Valid() {
			return contract.RequestEmployeeCreate{}, createExtras{}, errors.New("the gender is not a known value")
		}
		in.Gender = &gender
	}
	return in, extras, nil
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
		// Rule 13 (r2, AC104): the second transaction deletes the rows too; the header keeps the code and the row.
		if _, err := q.DeleteImportRowsOfBatch(ctx, batchID); err != nil {
			return fmt.Errorf("employee import: delete the staged rows of a failed batch: %w", err)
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
