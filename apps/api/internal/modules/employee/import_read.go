package employee

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The import readers (BR25, BR30, BR40, BR44; flow.md → Import batch; plan T13). Every reader uses one scope clause
// in SQL: the uploader reads its own batch; another account needs a non-empty stored company set (BR25, r11) whose
// companies are all in its list. A batch outside the scope is "no row" and answers 404, also after the rows are gone.

// ImportBatchQuery is the validated query of the batch list. Empty text means "no filter".
type ImportBatchQuery struct {
	Page, Take        int32
	Status            string
	UploaderMe        bool
	SortBy, SortOrder string
	Echo              contract.QueryEcho
}

// ImportRowQuery is the validated query of the row list. Tab is one of all, error, warning, duplicate, ready.
type ImportRowQuery struct {
	Page, Take int32
	Tab        string
	SortOrder  string
	Echo       contract.QueryEcho
}

// importReadOptions is the transaction of every multi-statement read: one snapshot, so a publish that commits
// between two statements does not show a batch in two states (L389).
var importReadOptions = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

// readSnapshot runs fn in one read-only repeatable-read transaction.
func (s *Service) readSnapshot(ctx context.Context, fn func(tx pgx.Tx, q *store.Queries) error) error {
	tx, err := s.pool.BeginTx(ctx, importReadOptions)
	if err != nil {
		return fmt.Errorf("employee import: begin read: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return fn(tx, store.New(tx))
}

// importReader is the account of a read and its company scope.
type importReader struct {
	id       string
	scope    rbac.Scope
	companyI []string
}

func (s *Service) importReader(ctx context.Context, tx pgx.Tx) (importReader, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return importReader{}, err
	}
	scope, err := rbac.CompanyScope(ctx, tx, user)
	if err != nil {
		return importReader{}, err
	}
	ids := scope.IDs
	if ids == nil {
		ids = []string{}
	}
	return importReader{id: user.ID, scope: scope, companyI: ids}, nil
}

// ListImportBatches lists the batches in scope (BR40). `UploaderMe` only narrows. `page × take` stays at or below 10,000 (D10).
func (s *Service) ListImportBatches(ctx context.Context, in ImportBatchQuery) (contract.ResponseEmployeeImportBatchList, error) {
	if err := httpx.CheckListWindow(int(in.Page), int(in.Take)); err != nil {
		return contract.ResponseEmployeeImportBatchList{}, err
	}
	if in.Status != "" && !contract.EmployeeImportStatus(in.Status).Valid() {
		return contract.ResponseEmployeeImportBatchList{}, invalid("invalid_value", "Status tidak dikenal", "status")
	}
	switch in.SortBy {
	case "created_at", "status", "total_rows":
	default:
		return contract.ResponseEmployeeImportBatchList{}, invalid("invalid_value", "Kolom urutan tidak dikenal", "sortBy")
	}
	if in.SortOrder != "asc" && in.SortOrder != "desc" {
		return contract.ResponseEmployeeImportBatchList{}, invalid("invalid_value", "Arah urutan tidak dikenal", "sortOrder")
	}

	var out contract.ResponseEmployeeImportBatchList
	err := s.readSnapshot(ctx, func(tx pgx.Tx, q *store.Queries) error {
		reader, err := s.importReader(ctx, tx)
		if err != nil {
			return err
		}
		status := pgtype.Text{}
		if in.Status != "" {
			status = pgtype.Text{String: in.Status, Valid: true}
		}
		batches, err := q.ListImportBatches(ctx, store.ListImportBatchesParams{
			Me: reader.id, ScopeAll: reader.scope.All, CompanyIds: reader.companyI, Status: status, UploaderMe: in.UploaderMe,
			SortBy: in.SortBy, SortOrder: in.SortOrder, RowLimit: in.Take, RowOffset: (in.Page - 1) * in.Take, //nolint:gosec // the list window caps both at 10000
		})
		if err != nil {
			return fmt.Errorf("employee import: list batches: %w", err)
		}
		total, err := q.CountImportBatches(ctx, store.CountImportBatchesParams{
			Me: reader.id, ScopeAll: reader.scope.All, CompanyIds: reader.companyI, Status: status, UploaderMe: in.UploaderMe,
		})
		if err != nil {
			return fmt.Errorf("employee import: count batches: %w", err)
		}
		items, err := s.batchResponses(ctx, tx, q, reader.id, batches)
		if err != nil {
			return err
		}
		echo := in.Echo
		if echo == nil {
			echo = contract.QueryEcho{"page": in.Page, "take": in.Take, "sortBy": in.SortBy, "sortOrder": in.SortOrder}
		}
		out = contract.ResponseEmployeeImportBatchList{Items: items, Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: echo}
		return nil
	})
	return out, err
}

// ImportBatch reads one batch in scope. A batch outside the scope, and an unknown id, answer 404 (BR25, S05).
func (s *Service) ImportBatch(ctx context.Context, id string) (contract.ResponseEmployeeImportBatch, error) {
	var out contract.ResponseEmployeeImportBatch
	err := s.readSnapshot(ctx, func(tx pgx.Tx, q *store.Queries) error {
		batch, reader, err := s.readableBatch(ctx, tx, q, id)
		if err != nil {
			return err
		}
		items, err := s.batchResponses(ctx, tx, q, reader.id, []store.EmployeeImportBatch{batch})
		if err != nil {
			return err
		}
		out = items[0]
		return nil
	})
	return out, err
}

// readableBatch is the one scope check of every reader: the batch row, or a 404.
func (s *Service) readableBatch(ctx context.Context, tx pgx.Tx, q *store.Queries, id string) (store.EmployeeImportBatch, importReader, error) {
	reader, err := s.importReader(ctx, tx)
	if err != nil {
		return store.EmployeeImportBatch{}, importReader{}, err
	}
	batch, err := q.ReadImportBatch(ctx, store.ReadImportBatchParams{
		ID: id, Me: reader.id, ScopeAll: reader.scope.All, CompanyIds: reader.companyI,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.EmployeeImportBatch{}, importReader{}, notFound("Batch impor tidak ditemukan")
	}
	if err != nil {
		return store.EmployeeImportBatch{}, importReader{}, fmt.Errorf("employee import: read batch: %w", err)
	}
	return batch, reader, nil
}

// ListImportRows lists the staged rows of a batch in scope (BR28, BR44): one status tab, `row_number` order. The list
// is empty after a final state (BR36). The NIK is masked in SQL and no address is read.
func (s *Service) ListImportRows(ctx context.Context, id string, in ImportRowQuery) (contract.ResponseEmployeeImportRowList, error) {
	if err := httpx.CheckListWindow(int(in.Page), int(in.Take)); err != nil {
		return contract.ResponseEmployeeImportRowList{}, err
	}
	if !contract.EmployeeImportRowFilter(in.Tab).Valid() {
		return contract.ResponseEmployeeImportRowList{}, invalid("invalid_value", "Tab status tidak dikenal", "state")
	}
	if in.SortOrder != "asc" && in.SortOrder != "desc" {
		return contract.ResponseEmployeeImportRowList{}, invalid("invalid_value", "Arah urutan tidak dikenal", "sortOrder")
	}

	var out contract.ResponseEmployeeImportRowList
	err := s.readSnapshot(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if _, _, err := s.readableBatch(ctx, tx, q, id); err != nil {
			return err
		}
		rows, err := q.ListImportRows(ctx, store.ListImportRowsParams{
			BatchID: id, Tab: in.Tab, SortOrder: in.SortOrder, RowLimit: in.Take, RowOffset: (in.Page - 1) * in.Take, //nolint:gosec // the list window caps both at 10000
		})
		if err != nil {
			return fmt.Errorf("employee import: list rows: %w", err)
		}
		total, err := q.CountImportRows(ctx, store.CountImportRowsParams{BatchID: id, Tab: in.Tab})
		if err != nil {
			return fmt.Errorf("employee import: count rows: %w", err)
		}
		items := make([]contract.ResponseEmployeeImportRow, len(rows))
		for i, row := range rows {
			item, err := importRowResponse(row)
			if err != nil {
				return err
			}
			items[i] = item
		}
		echo := in.Echo
		if echo == nil {
			echo = contract.QueryEcho{"page": in.Page, "take": in.Take, "state": in.Tab, "sortBy": "row_number", "sortOrder": in.SortOrder}
		}
		out = contract.ResponseEmployeeImportRowList{Items: items, Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: echo}
		return nil
	})
	return out, err
}

// importRowResponse maps one stored row. A stored issue is `{severity, column, code}`, never a cell value (BR28). The
// wire item is `ImportRowIssue`: it takes the number of its row, so a row that was staged before the platform
// adoption needs no data change (BR64, A-ADP1). An empty stored column is a row-level issue: a null column.
func importRowResponse(row store.ListImportRowsRow) (contract.ResponseEmployeeImportRow, error) {
	var stored []struct{ Severity, Column, Code string }
	if err := json.Unmarshal([]byte(row.Issues), &stored); err != nil {
		return contract.ResponseEmployeeImportRow{}, fmt.Errorf("employee import: decode the issues of row %d: %w", row.RowNumber, err)
	}
	issues := make([]contract.ImportRowIssue, len(stored))
	for i, is := range stored {
		issues[i] = contract.ImportRowIssue{
			RowNumber: int(row.RowNumber),
			Severity:  contract.ImportIssueSeverity(is.Severity),
			Column:    nonEmpty(is.Column),
			Code:      is.Code,
		}
	}
	return contract.ResponseEmployeeImportRow{
		RowNumber: int(row.RowNumber), State: contract.EmployeeImportRowState(row.State), HasWarning: row.HasWarning, Issues: issues,
		Values: contract.ResponseEmployeeImportRowValues{
			CompanyCode: textPtr(row.CompanyCode), FullName: textPtr(row.FullName), PreferredName: textPtr(row.PreferredName),
			Email: textPtr(row.Email), JoinDate: textPtr(row.JoinDate), BirthDate: textPtr(row.BirthDate),
			Gender: textPtr(row.Gender), Phone: textPtr(row.Phone), PersonalEmail: textPtr(row.PersonalEmail),
			Division: textPtr(row.DivisionName), Position: textPtr(row.PositionName), LocationCode: textPtr(row.LocationCode),
			EmployeeType: textPtr(row.EmployeeType), WorkArrangement: textPtr(row.WorkArrangement),
			ManagerNumber: textPtr(row.ManagerNumber), EmployeeNumber: textPtr(row.EmployeeNumberValue),
			ResignDate: textPtr(row.ResignDate), BirthPlace: textPtr(row.BirthPlace), Religion: textPtr(row.Religion),
			MaritalStatus: textPtr(row.MaritalStatus), BloodType: textPtr(row.BloodType), NikMasked: nonEmpty(row.NikMasked),
			Grade: textPtr(row.Grade), EmployeeClass: textPtr(row.EmployeeClass), JobLevel: textPtr(row.JobLevel),
		},
	}, nil
}

// nonEmpty is nil for an empty string, so a row with no NIK has a null `nik_masked`.
func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// batchResponses maps a page of batches. The company sets, the new positions and Jabatan, and the credential files
// of the whole page come from one statement each (D09).
func (s *Service) batchResponses(ctx context.Context, tx pgx.Tx, q *store.Queries, me string, batches []store.EmployeeImportBatch) ([]contract.ResponseEmployeeImportBatch, error) {
	if len(batches) == 0 {
		return []contract.ResponseEmployeeImportBatch{}, nil
	}
	today := s.businessDate()
	expiryDays, err := s.hr.ImportExpiryDays(ctx, tx, today)
	if err != nil {
		return nil, fmt.Errorf("employee import: read the expiry days: %w", err)
	}
	ttlHours, err := s.hr.ImportCredentialTTLHours(ctx, tx, today)
	if err != nil {
		return nil, fmt.Errorf("employee import: read the credential TTL: %w", err)
	}
	ids := make([]string, len(batches))
	for i, b := range batches {
		ids[i] = b.ID
	}
	companyRows, err := q.ListImportBatchCompanies(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("employee import: read the company sets: %w", err)
	}
	objectRows, err := q.ListImportNewObjects(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("employee import: read the new objects: %w", err)
	}
	credentialRows, err := q.ListImportCredentialBatches(ctx, store.ListImportCredentialBatchesParams{
		BatchIds: ids, TtlHours: int32(ttlHours), //nolint:gosec // the Settings bound is 1 to 72
	})
	if err != nil {
		return nil, fmt.Errorf("employee import: read the credential files: %w", err)
	}

	companies := map[string][]contract.EmployeeCompanyRef{}
	for _, c := range companyRows {
		companies[c.BatchID] = append(companies[c.BatchID], contract.EmployeeCompanyRef{Id: c.CompanyID, Code: c.CompanyCode, Name: c.CompanyName})
	}
	objects := map[string][]contract.ResponseEmployeeImportNewObject{}
	for _, o := range objectRows {
		objects[o.BatchID] = append(objects[o.BatchID], contract.ResponseEmployeeImportNewObject{
			Kind: contract.EmployeeImportNewObjectKind(o.Kind), Name: o.Name, DivisionName: o.DivisionName, RowCount: int(o.RowCount),
		})
	}

	out := make([]contract.ResponseEmployeeImportBatch, len(batches))
	for i, b := range batches {
		refs := companies[b.ID]
		if refs == nil {
			refs = []contract.EmployeeCompanyRef{}
		}
		newObjects := objects[b.ID]
		if newObjects == nil {
			newObjects = []contract.ResponseEmployeeImportNewObject{}
		}
		source := contract.EmployeeImportSource(b.SourceFormat)
		newPositions, newJabatan, expiry := int(b.NewPositionCount), int(b.NewJabatanCount), expiryDays
		credentials := slices.Contains(credentialRows, b.ID)
		out[i] = contract.ResponseEmployeeImportBatch{
			Id: b.ID, Reference: b.Reference, Status: contract.EmployeeImportStatus(b.Status), UploaderName: b.UploaderName,
			UploadedByMe: b.UploaderAccountID == me, TemplateVersion: int(b.TemplateVersion), ContentHash: b.ContentHash,
			TotalRows: int(b.TotalRows), ReadyRows: int(b.ReadyRows), DuplicateRows: int(b.DuplicateRows),
			WarningRows: int(b.WarningRows), ErrorRows: int(b.ErrorRows), CreatedCount: int(b.CreatedCount),
			Companies: refs, WarningsAcknowledgedAt: timePtr(b.WarningsAckAt), SubmittedAt: timePtr(b.SubmittedAt),
			DecidedByName: textPtr(b.DecidedByName), DecidedAt: timePtr(b.DecidedAt), DecisionReason: textPtr(b.DecisionReason),
			PublishStartedAt: timePtr(b.PublishStartedAt), PublishFinishedAt: timePtr(b.PublishFinishedAt),
			FailedRowNumber: intPtr(b.FailedRowNumber), FailedCode: failurePtr(b.FailedCode), RowsPurgedAt: timePtr(b.RowsPurgedAt),
			SourceFormat: &source, NewPositionCount: &newPositions, NewJabatanCount: &newJabatan,
			ResignCount: int(b.ResignCount), FileNumberCount: int(b.FileNumberCount), AutoNumberCount: int(b.AutoNumberCount),
			NewObjects: &newObjects, CredentialsAvailable: &credentials, ExpiryDays: &expiry,
			CreatedAt: jsontime.Time(b.CreatedAt.Time), UpdatedAt: jsontime.Time(b.UpdatedAt.Time),
		}
	}
	return out, nil
}

func timePtr(t pgtype.Timestamptz) *jsontime.Time {
	if !t.Valid {
		return nil
	}
	v := jsontime.Time(t.Time)
	return &v
}

func intPtr(i pgtype.Int4) *int {
	if !i.Valid {
		return nil
	}
	v := int(i.Int32)
	return &v
}

func failurePtr(t pgtype.Text) *contract.EmployeeImportFailure {
	if !t.Valid {
		return nil
	}
	v := contract.EmployeeImportFailure(t.String)
	return &v
}
