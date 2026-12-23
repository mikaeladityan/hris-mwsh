package employee

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The decisions of an import batch (BR29 to BR31, BR35, BR36, BR41; flow.md → Batch state machine; plan T14): submit,
// approve, reject, and cancel. Each is one conditional move of the state under the batch row lock (D12, D14 step 0).
// The check order is fixed (api.md, AC83): 401, 403 permission, 404 scope, 403 not the uploader, then the state and
// the content checks (409, 422).

// Error codes of api.md → Error cases.
const (
	CodeImportContentChanged          = "IMPORT_CONTENT_CHANGED"
	CodeImportNotSubmittable          = "IMPORT_NOT_SUBMITTABLE"
	CodeImportWarningsNotAcknowledged = "IMPORT_WARNINGS_NOT_ACKNOWLEDGED"
)

// importReasonMaxLength is the length of the reject reason that the column check allows (data.md).
const importReasonMaxLength = 500

// decision describes what the shared steps of a decision check.
type decision struct {
	// perm is the permission key of the action.
	perm string
	// everyCompany makes the scope strict: the stored company set is not empty and every company is in the actor's
	// list (BR31, approve and reject). Without it the reader scope of the batch applies (BR25).
	everyCompany bool
	// uploaderOnly allows only the account that uploaded the batch (BR30, submit and cancel).
	uploaderOnly bool
}

// decide runs the steps that every decision shares, then move, in one transaction: the permission, the scope, the
// batch row lock, and the uploader check. It answers the batch as the readers of T13 show it.
func (s *Service) decide(ctx context.Context, id string, d decision,
	move func(tx pgx.Tx, q *store.Queries, batch store.EmployeeImportBatch, user auth.User) error,
) (contract.ResponseEmployeeImportBatch, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseEmployeeImportBatch{}, err
	}
	if !rbac.HasPerm(user, d.perm) {
		return contract.ResponseEmployeeImportBatch{}, httpx.Forbidden("Anda tidak berhak melakukan tindakan ini pada batch impor", "")
	}

	var out contract.ResponseEmployeeImportBatch
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if err := q.SetImportTimeouts(ctx, store.SetImportTimeoutsParams{
			LockTimeout:      fmt.Sprintf("%dms", defaultImportLimits.lockTimeout.Milliseconds()),
			StatementTimeout: fmt.Sprintf("%dms", defaultImportLimits.statementTimeout.Milliseconds()),
		}); err != nil {
			return fmt.Errorf("employee import: set timeouts: %w", err)
		}
		_, reader, err := s.readableBatch(ctx, tx, q, id) // 404 outside the reader scope
		if err != nil {
			return err
		}
		if d.everyCompany {
			if err := s.requireEveryCompany(ctx, q, id, reader); err != nil {
				return err
			}
		}
		batch, err := q.LockImportBatchForDecision(ctx, id) // step 0
		if isLockTimeout(err) {
			return importBusy()
		}
		if err != nil {
			return fmt.Errorf("employee import: lock batch: %w", err)
		}
		if d.uploaderOnly && batch.UploaderAccountID != user.ID {
			return httpx.Forbidden("Hanya pengunggah batch yang dapat melakukan tindakan ini", "")
		}
		if err := move(tx, q, batch, user); err != nil {
			return err
		}
		fresh, _, err := s.readableBatch(ctx, tx, q, id)
		if err != nil {
			return err
		}
		items, err := s.batchResponses(ctx, tx, q, user.ID, []store.EmployeeImportBatch{fresh})
		if err != nil {
			return err
		}
		out = items[0]
		return nil
	})
	return out, err
}

// requireEveryCompany answers 404 unless the stored company set is not empty and every company is in the list of the
// actor (BR31, AC63). The 404 is the one of an unknown batch, so the actor learns nothing.
func (s *Service) requireEveryCompany(ctx context.Context, q *store.Queries, id string, reader importReader) error {
	set, err := q.ListImportBatchCompanies(ctx, []string{id})
	if err != nil {
		return fmt.Errorf("employee import: read the company set: %w", err)
	}
	if len(set) == 0 {
		return notFound("Batch impor tidak ditemukan")
	}
	for _, c := range set {
		if !reader.scope.Allows(c.CompanyID) {
			return notFound("Batch impor tidak ditemukan")
		}
	}
	return nil
}

func importBusy() *httpx.AppError {
	return httpx.Conflict("Batch impor sedang diproses oleh permintaan lain. Coba lagi sebentar lagi", "", nil)
}

func importStateConflict() *httpx.AppError {
	return httpx.Conflict("Status batch impor tidak mengizinkan tindakan ini", "", nil)
}

// requireStatus is the state check of a decision: the batch is in one of the allowed states, or 409.
func requireStatus(batch store.EmployeeImportBatch, allowed ...store.EmployeeImportStatus) error {
	for _, status := range allowed {
		if batch.Status == status {
			return nil
		}
	}
	return importStateConflict()
}

// requireSameContent recomputes the hash of the stored rows and compares it with the stored hash and with the hash of
// the body (BR31, AC65): rows that changed after the reader saw them, or a stale body, answer 409.
func requireSameContent(ctx context.Context, q *store.Queries, batch store.EmployeeImportBatch, bodyHash string) (string, error) {
	cells, err := q.ListImportRowCells(ctx, batch.ID)
	if err != nil {
		return "", fmt.Errorf("employee import: read the row cells: %w", err)
	}
	hash, err := importContentHashOfStored(cells)
	if err != nil {
		return "", err
	}
	if hash != batch.ContentHash || hash != bodyHash {
		return "", httpx.Conflict("Isi baris impor sudah berubah sejak terakhir dilihat. Muat ulang batch", CodeImportContentChanged, nil)
	}
	return hash, nil
}

// moveImport is the one conditional update of the state (D12). Zero rows means that the state moved under the lock.
func moveImport(ctx context.Context, q *store.Queries, from []store.EmployeeImportStatus, p store.UpdateImportDecisionParams) error {
	// pgx cannot encode an enum array, so the states travel as text.
	p.FromStatuses = make([]string, len(from))
	for i, status := range from {
		p.FromStatuses[i] = string(status)
	}
	moved, err := q.UpdateImportDecision(ctx, p)
	if err != nil {
		return fmt.Errorf("employee import: move the batch to %s: %w", p.ToStatus, err)
	}
	if moved == 0 {
		return importStateConflict()
	}
	return nil
}

// SubmitImportBatch moves a STAGED batch to SUBMITTED (BR31, BR34). Only the uploader submits. The batch needs no
// error row and at least one creatable row, and the warnings must be acknowledged when the batch has any.
func (s *Service) SubmitImportBatch(ctx context.Context, id string, in contract.RequestEmployeeImportSubmit) (contract.ResponseEmployeeImportBatch, error) {
	return s.decide(ctx, id, decision{perm: rbac.EmployeeImport, uploaderOnly: true},
		func(tx pgx.Tx, q *store.Queries, batch store.EmployeeImportBatch, user auth.User) error {
			if err := requireStatus(batch, store.EmployeeImportStatusSTAGED); err != nil {
				return err
			}
			if _, err := requireSameContent(ctx, q, batch, in.ContentHash); err != nil {
				return err
			}
			if batch.ErrorRows > 0 || batch.ReadyRows == 0 {
				return unprocessable(CodeImportNotSubmittable, "Batch tidak dapat diajukan: ada baris galat atau tidak ada baris yang dapat dibuat")
			}
			if batch.WarningRows > 0 && !in.WarningsAcknowledged {
				return unprocessable(CodeImportWarningsNotAcknowledged, "Peringatan pada batch harus dikonfirmasi sebelum diajukan")
			}
			if err := moveImport(ctx, q, []store.EmployeeImportStatus{store.EmployeeImportStatusSTAGED}, store.UpdateImportDecisionParams{
				ID: batch.ID, ToStatus: store.EmployeeImportStatusSUBMITTED, ActorID: user.ID,
				Acknowledged: batch.WarningRows > 0 && in.WarningsAcknowledged,
			}); err != nil {
				return err
			}
			// BR41: the batch id and the counts only; no cell value, no email.
			return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Impor karyawan batch %s diajukan: %d baris siap, %d peringatan",
				batch.ID, batch.ReadyRows, batch.WarningRows))
		})
}

// ApproveImportBatch moves a SUBMITTED batch to APPROVED and inserts the publish job in the same transaction (BR32,
// BR35, J02). Any account with the approve key may approve, also the uploader (BR31, Q3). A second call answers 409:
// the state moved, and the job is unique by batch id.
func (s *Service) ApproveImportBatch(ctx context.Context, id string, in contract.RequestEmployeeImportApprove) (contract.ResponseEmployeeImportBatch, error) {
	if s.importJobs == nil {
		return contract.ResponseEmployeeImportBatch{}, errors.New("employee import: no job client, the approve cannot queue the publish")
	}
	return s.decide(ctx, id, decision{perm: rbac.EmployeeImportApprove, everyCompany: true},
		func(tx pgx.Tx, q *store.Queries, batch store.EmployeeImportBatch, user auth.User) error {
			if err := requireStatus(batch, store.EmployeeImportStatusSUBMITTED); err != nil {
				return err
			}
			hash, err := requireSameContent(ctx, q, batch, in.ContentHash)
			if err != nil {
				return err
			}
			if err := moveImport(ctx, q, []store.EmployeeImportStatus{store.EmployeeImportStatusSUBMITTED}, store.UpdateImportDecisionParams{
				ID: batch.ID, ToStatus: store.EmployeeImportStatusAPPROVED, ActorID: user.ID, ActorName: user.Email, ContentHash: hash,
			}); err != nil {
				return err
			}
			// The job commits with the state (J02). A duplicate is skipped by the unique options (J03); under the
			// lock and the state check it cannot happen, and a skip is not an error.
			if _, err := s.importJobs.InsertTx(ctx, tx, ImportPublishArgs{BatchID: batch.ID}, nil); err != nil {
				return fmt.Errorf("employee import: insert the publish job: %w", err)
			}
			return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Impor karyawan batch %s disetujui: %d baris siap, %d duplikat dilewati",
				batch.ID, batch.ReadyRows, batch.DuplicateRows))
		})
}

// RejectImportBatch moves a SUBMITTED batch to REJECTED with a reason and deletes its staged rows in the same
// transaction (BR31, BR36). The reason is trimmed, required, and at most 500 characters.
func (s *Service) RejectImportBatch(ctx context.Context, id string, in contract.RequestEmployeeImportReject) (contract.ResponseEmployeeImportBatch, error) {
	reason := strings.TrimSpace(in.Reason)
	return s.decide(ctx, id, decision{perm: rbac.EmployeeImportApprove, everyCompany: true},
		func(tx pgx.Tx, q *store.Queries, batch store.EmployeeImportBatch, user auth.User) error {
			if err := requireStatus(batch, store.EmployeeImportStatusSUBMITTED); err != nil {
				return err
			}
			if reason == "" {
				return invalid("required", "Alasan penolakan wajib diisi", "reason")
			}
			if utf8.RuneCountInString(reason) > importReasonMaxLength {
				return invalid("too_big", "Alasan penolakan paling banyak 500 karakter", "reason")
			}
			if err := moveImport(ctx, q, []store.EmployeeImportStatus{store.EmployeeImportStatusSUBMITTED}, store.UpdateImportDecisionParams{
				ID: batch.ID, ToStatus: store.EmployeeImportStatusREJECTED, ActorID: user.ID, ActorName: user.Email,
				Reason: pgtype.Text{String: reason, Valid: true},
			}); err != nil {
				return err
			}
			return s.purgeAndLog(ctx, tx, q, batch, "ditolak")
		})
}

// CancelImportBatch moves a STAGED or SUBMITTED batch to CANCELLED and deletes its staged rows in the same
// transaction (BR29, BR36). Only the uploader cancels.
func (s *Service) CancelImportBatch(ctx context.Context, id string) (contract.ResponseEmployeeImportBatch, error) {
	return s.decide(ctx, id, decision{perm: rbac.EmployeeImport, uploaderOnly: true},
		func(tx pgx.Tx, q *store.Queries, batch store.EmployeeImportBatch, user auth.User) error {
			from := []store.EmployeeImportStatus{store.EmployeeImportStatusSTAGED, store.EmployeeImportStatusSUBMITTED}
			if err := requireStatus(batch, from...); err != nil {
				return err
			}
			if err := moveImport(ctx, q, from, store.UpdateImportDecisionParams{
				ID: batch.ID, ToStatus: store.EmployeeImportStatusCANCELLED, ActorID: user.ID,
			}); err != nil {
				return err
			}
			return s.purgeAndLog(ctx, tx, q, batch, "dibatalkan")
		})
}

// purgeAndLog deletes the staged rows in the transaction of the move (BR36) and writes the one activity line (BR41).
func (s *Service) purgeAndLog(ctx context.Context, tx pgx.Tx, q *store.Queries, batch store.EmployeeImportBatch, verb string) error {
	deleted, err := q.DeleteImportRowsOfBatch(ctx, batch.ID)
	if err != nil {
		return fmt.Errorf("employee import: delete the staged rows: %w", err)
	}
	return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Impor karyawan batch %s %s: %d baris dihapus", batch.ID, verb, deleted))
}
