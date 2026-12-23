package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// codeImportHasErrors is the 422 of a source preview with an error row (BR54).
const codeImportHasErrors = "IMPORT_HAS_ERRORS"

// ExecuteSourceImport queues the job of a previewed source run (api.md endpoint 27, BR54). It refuses, in this order:
// a run that is not the actor's (404), an old preview (400), a preview with an error row (422), and a worker run that
// is QUEUED or RUNNING (409 SYNC_RUNNING, BR33). Then one transaction moves the run to `queued`, inserts the unique
// job, and writes the activity line with the import id and the day count. It stores no snapshot: only the job does.
func (s *Service) ExecuteSourceImport(ctx context.Context, importID string) (contract.ImportEnqueued, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ImportEnqueued{}, err
	}
	src, err := s.requireSource()
	if err != nil {
		return contract.ImportEnqueued{}, err
	}
	if src.jobs == nil {
		return contract.ImportEnqueued{}, errors.New("calendar: the source import has no job client")
	}
	scope := sourceImportScope(user.ID)
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		run, err := s.runs().Get(ctx, tx, scope, importID)
		if err != nil {
			return err
		}
		if run.State == importrun.StatePreviewed {
			if !run.ExpiresAt.After(s.now()) {
				return importrun.ErrExpired
			}
			var preview struct {
				ErrorRows int `json:"error_rows"`
			}
			if err := json.Unmarshal(run.Preview, &preview); err != nil {
				return fmt.Errorf("read the preview of %s: %w", importID, err)
			}
			if preview.ErrorRows > 0 {
				return &httpx.AppError{Status: 422, Class: "ValidationError", Code: codeImportHasErrors, Message: "Berkas masih punya baris galat. Perbaiki berkas lalu unggah lagi"}
			}
			active, err := store.New(tx).HasActiveSourceRun(ctx)
			if err != nil {
				return fmt.Errorf("check the active source run: %w", err)
			}
			if active {
				return httpx.Conflict("Sinkronisasi sedang berjalan", codeSyncRunning, nil)
			}
		}
		if _, err := s.runs().Enqueue(ctx, tx, scope, importID, ""); err != nil {
			return err
		}
		if _, err := src.jobs.InsertTx(ctx, tx, SourceImportArgs{ImportID: importID, OwnerAccountID: user.ID}, nil); err != nil {
			return fmt.Errorf("insert the source import job: %w", err)
		}
		return s.logActivity(ctx, tx, fmt.Sprintf("Executed calendar source import %s: %d days", importID, run.TotalRows))
	})
	if err != nil {
		return contract.ImportEnqueued{}, importRunError(err)
	}
	return contract.ImportEnqueued{ImportId: importID, State: contract.ImportRunState(importrun.StateQueued)}, nil
}
