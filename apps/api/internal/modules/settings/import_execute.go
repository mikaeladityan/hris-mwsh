package settings

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// Error codes of the execute step that the platform leaves to the module (api.md → Import error cases).
const (
	importErrPreviewExpired = "IMPORT_PREVIEW_EXPIRED"
	importErrNoValidRows    = "IMPORT_NO_VALID_ROWS"
)

// ExecuteImport starts the job of a reviewed import (BR59). `Enqueue` (previewed → queued), the job insert, and the
// activity line commit in one transaction. A failed step rolls the whole back: the run stays `previewed` and the
// same import id can be executed again (BR52, J02). The reply mapping, in check order: unknown, foreign, or other-list
// run 404; a run that is not `previewed` 409; an expired preview 400; no valid row 400.
func (s *Service) ExecuteImport(ctx context.Context, list, importID, mode string) (contract.ImportEnqueued, error) {
	user, def, err := importContext(ctx, list)
	if err != nil {
		return contract.ImportEnqueued{}, err
	}
	if mode == "" {
		mode = importModeSkip
	}
	if mode != importModeSkip && mode != importModeUpdate {
		return contract.ImportEnqueued{}, invalid("invalid_value", "Mode impor tidak dikenal", "mode")
	}
	if s.jobs == nil {
		return contract.ImportEnqueued{}, errors.New("settings: execute import: no job client")
	}

	scope := importrun.Scope{Module: importPayloadModule, ImportType: def.Name, OwnerAccountID: user.ID}
	var out contract.ImportEnqueued
	err = s.inTx(ctx, func(tx pgx.Tx, _ *store.Queries) error {
		run, err := importrun.NewStore(s.pool).WithClock(s.now).Enqueue(ctx, tx, scope, importID, mode)
		if err != nil {
			return importExecuteError(err)
		}
		args := ImportArgs{ImportID: run.ID, List: def.Name, ActorID: user.ID, ActorEmail: actorEmail(user)}
		if _, err := s.jobs.InsertTx(ctx, tx, args, nil); err != nil {
			return fmt.Errorf("insert import job: %w", err)
		}
		out = contract.ImportEnqueued{ImportId: run.ID, State: contract.ImportRunState(run.State)}
		// The line names the list, the mode, and the row count. It holds no cell value (BR55).
		return s.logActivity(ctx, tx, activity.Create,
			fmt.Sprintf("Impor %s dimulai: mode %s, %d baris valid", def.Name, mode, run.TotalRows))
	})
	return out, err
}

// importExecuteError maps the errors of Enqueue to the reply of BR59. Any other error stays a 500.
func importExecuteError(err error) error {
	switch {
	case errors.Is(err, importrun.ErrNotFound):
		return notFound("Impor tidak ditemukan")
	case errors.Is(err, importrun.ErrNotPreviewed):
		return conflict("Impor ini sudah dijalankan")
	case errors.Is(err, importrun.ErrExpired):
		return httpx.BadRequest("Pratinjau sudah kedaluwarsa. Unggah ulang berkas.", importErrPreviewExpired)
	case errors.Is(err, importrun.ErrNoValidRows):
		return httpx.BadRequest("Tidak ada baris valid untuk diimpor.", importErrNoValidRows)
	}
	return fmt.Errorf("enqueue import: %w", err)
}
