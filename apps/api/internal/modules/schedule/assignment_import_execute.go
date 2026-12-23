package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// The codes of the execute answers (api.md → Error codes of the import).
const (
	codeImportExpired     = "IMPORT_PREVIEW_EXPIRED"
	codeImportNoValidRows = "IMPORT_NO_VALID_ROWS"
)

func (s *Service) runs() *importrun.Store { return importrun.NewStore(s.pool).WithClock(s.now) }

// importRunError maps the errors of the run store to the answers of the import routes (BR43, S05).
func importRunError(err error) error {
	switch {
	case errors.Is(err, importrun.ErrNotFound):
		return httpx.NotFound("Impor tidak ditemukan", "")
	case errors.Is(err, importrun.ErrNotPreviewed):
		return httpx.Conflict("Impor ini sudah dijalankan", "", nil)
	case errors.Is(err, importrun.ErrExpired):
		return httpx.BadRequest("Pratinjau kedaluwarsa. Unggah berkas lagi", codeImportExpired)
	case errors.Is(err, importrun.ErrNoValidRows):
		return httpx.BadRequest("Tidak ada baris valid untuk dijalankan", codeImportNoValidRows)
	}
	return err
}

func assignmentRunScope(accountID string) importrun.Scope {
	return importrun.Scope{Module: importModule, ImportType: assignmentImportType, OwnerAccountID: accountID}
}

// AssignmentImportRun reads an assignment import run of the actor without its payload. A run of another account,
// module, or type, and an unknown or malformed id, answer 404 (S05). The caller turns a previewed run into 404 too.
func (s *Service) AssignmentImportRun(ctx context.Context, importID string) (importrun.Run, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return importrun.Run{}, err
	}
	run, err := s.runs().GetStatus(ctx, s.pool, assignmentRunScope(user.ID), importID)
	if err != nil {
		return importrun.Run{}, importRunError(err)
	}
	return run, nil
}

// ExecuteAssignmentImport queues the job of a previewed run (BR43). In one transaction it moves the run from
// `previewed` to `queued`, inserts the unique job, and writes the activity line. A second execute answers 409 and two
// parallel executes make one job, because the conditional update of the run has one winner (J03, D03). A run of
// another account answers 404, a preview with no valid row or an expired one answers 400.
func (s *Service) ExecuteAssignmentImport(ctx context.Context, importID string) (contract.ImportEnqueued, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ImportEnqueued{}, err
	}
	if s.jobs == nil {
		return contract.ImportEnqueued{}, errors.New("schedule: the assignment import has no job client")
	}
	scope := assignmentRunScope(user.ID)
	access, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ImportEnqueued{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		run, err := s.runs().Get(ctx, tx, scope, importID)
		if err != nil {
			return err
		}
		// The preview kept the companies that the actor could reach then. The access list may have changed since (up to
		// the preview TTL), so the execute checks it again. A company out of scope looks like an unknown run (S05).
		var payload assignmentImportPayload
		if len(run.Payload) > 0 {
			if err := json.Unmarshal(run.Payload, &payload); err != nil {
				return fmt.Errorf("read the payload of %s: %w", importID, err)
			}
		}
		for _, it := range payload.Items {
			if !access.Allows(it.CompanyID) {
				return importrun.ErrNotFound
			}
		}
		var preview struct {
			ErrorRows int `json:"error_rows"`
		}
		if err := json.Unmarshal(run.Preview, &preview); err != nil {
			return fmt.Errorf("read the preview of %s: %w", importID, err)
		}
		if _, err := s.runs().Enqueue(ctx, tx, scope, importID, ""); err != nil {
			return err
		}
		if _, err := s.jobs.InsertTx(ctx, tx, AssignmentImportArgs{ImportID: importID, OwnerAccountID: user.ID}, nil); err != nil {
			return fmt.Errorf("insert the import job: %w", err)
		}
		return s.activity.LogTx(ctx, tx, activity.Update,
			fmt.Sprintf("Mulai impor penetapan %s: %d baris valid, %d baris salah", importID, run.TotalRows, preview.ErrorRows))
	})
	if err != nil {
		return contract.ImportEnqueued{}, importRunError(err)
	}
	return contract.ImportEnqueued{ImportId: importID, State: contract.ImportRunState(importrun.StateQueued)}, nil
}
