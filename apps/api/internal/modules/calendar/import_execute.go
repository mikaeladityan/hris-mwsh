package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// The codes of the execute answers (api.md → Error codes).
const (
	codeImportExpired      = "IMPORT_PREVIEW_EXPIRED"
	codeImportNoValidRows  = "IMPORT_NO_VALID_ROWS"
	importQueuedStateLabel = importrun.StateQueued
)

// entryImportNamespace is the UUID v5 namespace of the keys of the import requests (calendar BR48).
var entryImportNamespace = uuid.MustParse("6f1b2c3e-7a14-4d5b-9e60-3c8f0a1d2b47")

// EntryImportRequestKey is the idempotency key of the request that one import makes for one calendar: a UUID v5 of the
// import id and the calendar id. A retry of the group finds its request by it and makes no second one (BR48, S11).
func EntryImportRequestKey(importID, calendarID string) string {
	return uuid.NewSHA1(entryImportNamespace, []byte(importID+":"+calendarID)).String()
}

func (s *Service) runs() *importrun.Store { return importrun.NewStore(s.pool).WithClock(s.now) }

// importRunError maps the errors of the run store to the answers of api.md endpoint 23 and 27.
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

// EntryImportRun reads an entry import run of the actor without its payload (BR47). A run of another account, module,
// or type, or an unknown or malformed id, answers 404. The caller turns a previewed run into a 404 too.
func (s *Service) EntryImportRun(ctx context.Context, importID string) (importrun.Run, error) {
	return s.importRunOf(ctx, entryImportType, importID)
}

// SourceImportRun is EntryImportRun for the source CSV import (api.md endpoint 28).
func (s *Service) SourceImportRun(ctx context.Context, importID string) (importrun.Run, error) {
	return s.importRunOf(ctx, sourceImportType, importID)
}

func (s *Service) importRunOf(ctx context.Context, importType, importID string) (importrun.Run, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return importrun.Run{}, err
	}
	run, err := s.runs().GetStatus(ctx, s.pool, importrun.Scope{Module: importModule, ImportType: importType, OwnerAccountID: user.ID}, importID)
	if err != nil {
		return importrun.Run{}, importRunError(err)
	}
	return run, nil
}

// ExecuteEntryImport queues the job of a previewed run (api.md endpoint 23, BR48). In one transaction it moves the
// run from `previewed` to `queued`, inserts the unique job, and writes the activity line with the import id and the
// counts of valid and error rows. A second execute answers 409 and two parallel executes make one job (J03). A
// run of another account, module, or type answers 404 (BR47). The handler makes no outbound call.
func (s *Service) ExecuteEntryImport(ctx context.Context, importID string) (contract.ImportEnqueued, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ImportEnqueued{}, err
	}
	src, err := s.requireSource()
	if err != nil {
		return contract.ImportEnqueued{}, err
	}
	if src.jobs == nil {
		return contract.ImportEnqueued{}, errors.New("calendar: the entry import has no job client")
	}
	scope := importrun.Scope{Module: importModule, ImportType: entryImportType, OwnerAccountID: user.ID}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		run, err := s.runs().Get(ctx, tx, scope, importID)
		if err != nil {
			return err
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
		if _, err := src.jobs.InsertTx(ctx, tx, EntryImportArgs{ImportID: importID, OwnerAccountID: user.ID}, nil); err != nil {
			return fmt.Errorf("insert the import job: %w", err)
		}
		return s.logActivity(ctx, tx, fmt.Sprintf("Executed calendar entry import %s: %d valid rows, %d error rows", importID, run.TotalRows, preview.ErrorRows))
	})
	if err != nil {
		return contract.ImportEnqueued{}, importRunError(err)
	}
	return contract.ImportEnqueued{ImportId: importID, State: contract.ImportRunState(importQueuedStateLabel)}, nil
}
