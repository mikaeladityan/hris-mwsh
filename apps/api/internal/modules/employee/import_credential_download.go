package employee

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The one-time credential download (BR55, plan T45; api.md → GET /import/batches/{id}/credentials).

// CodeImportCredentialKeyMissing is the 503 code of a deployment without IMPORT_CREDENTIAL_KEY (BR55).
const CodeImportCredentialKeyMissing = "IMPORT_CREDENTIAL_KEY_MISSING" //nolint:gosec // an error code, not a secret

// CredentialFile is the decrypted credential file and the name it is sent under.
type CredentialFile struct {
	Name string
	Body []byte
}

// DownloadImportCredentials returns the credential file of a PUBLISHED batch, once. The check order is fixed (AC116):
// permission 403, scope 404, not the uploader 403, state 409, then the read. The read locks the file row, decrypts,
// deletes the row, and writes the activity line in one transaction. The caller writes the body after the commit, so
// a failed commit never hands out a file that stays stored. A file that does not decrypt answers 500 and stays (AC118).
func (s *Service) DownloadImportCredentials(ctx context.Context, id string) (CredentialFile, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return CredentialFile{}, err
	}
	if !rbac.HasPerm(user, rbac.EmployeeImport) {
		return CredentialFile{}, httpx.Forbidden("Anda tidak berhak mengunduh berkas kredensial", "")
	}

	var out CredentialFile
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if err := q.SetImportTimeouts(ctx, store.SetImportTimeoutsParams{
			LockTimeout:      fmt.Sprintf("%dms", defaultImportLimits.lockTimeout.Milliseconds()),
			StatementTimeout: fmt.Sprintf("%dms", defaultImportLimits.statementTimeout.Milliseconds()),
		}); err != nil {
			return fmt.Errorf("employee import: set timeouts: %w", err)
		}
		if _, _, err := s.readableBatch(ctx, tx, q, id); err != nil { // 404 outside the reader scope
			return err
		}
		batch, err := q.LockImportBatchForDecision(ctx, id) // step 0
		if isLockTimeout(err) {
			return importBusy()
		}
		if err != nil {
			return fmt.Errorf("employee import: lock batch: %w", err)
		}
		if batch.UploaderAccountID != user.ID {
			return httpx.Forbidden("Hanya pengunggah batch yang dapat mengunduh berkas kredensial", "")
		}
		if err := requireStatus(batch, store.EmployeeImportStatusPUBLISHED); err != nil {
			return err
		}
		if len(s.credentialKey) == 0 {
			return httpx.ServiceUnavailable("Kunci berkas kredensial belum diatur di server", CodeImportCredentialKeyMissing, 0)
		}
		file, err := q.LockImportCredentials(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("Berkas kredensial tidak tersedia")
		}
		if isLockTimeout(err) {
			return importBusy()
		}
		if err != nil {
			return fmt.Errorf("employee import: lock the credential file: %w", err)
		}
		body, err := decryptCredentials(s.credentialKey, id, file.Ciphertext)
		if err != nil {
			return err // a plain error answers 500 and rolls back: the file stays
		}
		if _, err := q.DeleteImportCredentials(ctx, id); err != nil {
			return fmt.Errorf("employee import: delete the credential file: %w", err)
		}
		// BR41, BR55: the batch id, the count, and the actor; never a value.
		if err := s.activity.LogTx(ctx, tx, activity.Delete,
			fmt.Sprintf("Berkas kredensial impor batch %s diunduh: %d akun", batch.ID, file.AccountCount)); err != nil {
			return err
		}
		out = CredentialFile{Name: "kredensial-" + batch.Reference + ".csv", Body: body}
		return nil
	})
	if err != nil {
		return CredentialFile{}, err
	}
	return out, nil
}

// importCredentials is GET /import/batches/{id}/credentials. The route chain checks the permission and refuses
// act-as; the service owns the rest of the check order.
func (h handler) importCredentials(w http.ResponseWriter, r *http.Request) error {
	file, err := h.svc.DownloadImportCredentials(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	defer clear(file.Body)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="`+file.Name+`"`)
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(file.Body)
	return err
}
