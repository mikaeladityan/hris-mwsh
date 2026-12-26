// Package importrun keeps the run record of a CSV import: the previewed rows, the state of
// the River job, its progress, and its result (docs/modules/import-platform/data.md).
//
// A module keeps its own columns, row rules, job args, worker, and bulk write. This package
// gives it the table access with the owner scope (BR10), the conditional state moves (D03), the
// chunk runner with resume (BR13), the error handler of the worker (BR14), the status body
// (BR12), and the cleanup job (BR16). It imports no module (A08).
package importrun

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"math/bits"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun/store"
)

// Run states. `previewed` is internal: the contract shows the other four (BR12).
const (
	StatePreviewed = "previewed"
	StateQueued    = "queued"
	StateActive    = "active"
	StateCompleted = "completed"
	StateFailed    = "failed"
)

// Fixed failure codes of a run (BR14). The API never returns a raw error.
const (
	FailedInvalidPayload = "INVALID_PAYLOAD"
	FailedInternal       = "INTERNAL"
)

const (
	// PreviewTTL is how long a previewed run stays valid (BR16).
	PreviewTTL = 30 * time.Minute
	// FinishedRetention is how long a finished run stays readable (BR16).
	FinishedRetention = 7 * 24 * time.Hour
)

var (
	// ErrNotFound: no run, or a run of another owner, module, or import type (BR10).
	ErrNotFound = errors.New("importrun: run not found")
	// ErrNotPreviewed: the run is not in the previewed state (a second execute).
	ErrNotPreviewed = errors.New("importrun: run is not previewed")
	// ErrExpired: the preview passed its expiry time (BR16).
	ErrExpired = errors.New("importrun: preview expired")
	// ErrNoValidRows: execute with 0 valid rows (BR21).
	ErrNoValidRows = errors.New("importrun: no valid rows")
	// ErrNotQueued: Start found a run that is neither queued nor active.
	ErrNotQueued = errors.New("importrun: run is not queued or active")
	// ErrNotActive: Complete found a run that is not active.
	ErrNotActive = errors.New("importrun: run is not active")
	// ErrChunkConflict: AdvanceTx did not find the run at the chunk before this one.
	ErrChunkConflict = errors.New("importrun: chunk already written or run not active")
)

// Scope is the owner, the module, and the import type of a run (BR10). The owner is the
// account id, never the email: an email can change and another account can take it.
type Scope struct {
	Module         string
	ImportType     string
	OwnerAccountID string
}

// Run is one row of import_runs. Payload and Preview are nil on a Run from GetStatus.
type Run struct {
	ID             string
	Module         string
	ImportType     string
	OwnerAccountID string
	State          string
	Progress       int
	TotalRows      int
	ChunkTotal     int
	ChunksDone     int
	Mode           string
	PayloadHash    string
	Preview        json.RawMessage
	Payload        json.RawMessage
	Result         json.RawMessage
	FailedCode     string
	ExpiresAt      time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// CreateParams are the values of a new previewed run.
type CreateParams struct {
	// ID is the import_id. Empty makes a new one. A module that puts the id in its preview
	// body calls NewID first.
	ID string
	Scope
	// TotalRows is the count of valid rows in Payload (the chunk basis).
	TotalRows int
	// ChunkTotal is the number of spans (BR13). A value below 1 is stored as 1: the table
	// requires it, and Enqueue refuses a run with no valid row anyway.
	ChunkTotal int
	// Preview is the JSON of the preview body.
	Preview json.RawMessage
	// Payload is the JSON of the valid rows. Nil for a preview with no valid row.
	Payload json.RawMessage
	// PayloadHash is the sha256 of Payload in hex. Empty makes it from Payload.
	PayloadHash string
}

// NewID makes an import_id.
func NewID() string { return uuid.NewString() }

// Store reads and writes import_runs. Every query takes a store.DBTX, so a module service can
// pass its own transaction. The methods without a q or tx use the DBTX of NewStore.
type Store struct {
	db  store.DBTX
	now func() time.Time
}

// NewStore returns a Store over a pool, or over any store.DBTX.
func NewStore(db store.DBTX) *Store { return &Store{db: db, now: time.Now} }

// WithClock returns a Store that reads time from now. A test uses it to move the clock.
func (s *Store) WithClock(now func() time.Time) *Store { return &Store{db: s.db, now: now} }

// Create inserts a previewed run that expires after PreviewTTL.
func (s *Store) Create(ctx context.Context, q store.DBTX, p CreateParams) (Run, error) {
	id := p.ID
	if id == "" {
		id = NewID()
	}
	pgID, ok := parseID(id)
	if !ok {
		return Run{}, errors.New("importrun: id is not a uuid")
	}
	chunks := p.ChunkTotal
	if chunks < 1 {
		chunks = 1
	}
	hash := p.PayloadHash
	if hash == "" {
		sum := sha256.Sum256(p.Payload)
		hash = hex.EncodeToString(sum[:])
	}
	now := s.now()
	row, err := store.New(q).CreateImportRun(ctx, store.CreateImportRunParams{
		ID:             pgID,
		Module:         p.Module,
		ImportType:     p.ImportType,
		OwnerAccountID: p.OwnerAccountID,
		TotalRows:      clampInt32(p.TotalRows),
		ChunkTotal:     clampInt32(chunks),
		PayloadHash:    hash,
		Preview:        p.Preview,
		Payload:        p.Payload,
		ExpiresAt:      pgtype.Timestamptz{Time: now.Add(PreviewTTL), Valid: true},
		Now:            pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		return Run{}, err
	}
	return fromRow(row), nil
}

// Get returns the full run, with its payload, or ErrNotFound for a missing id, another
// owner, another module, or another import type (BR10). A malformed id is also ErrNotFound.
func (s *Store) Get(ctx context.Context, q store.DBTX, scope Scope, id string) (Run, error) {
	pgID, ok := parseID(id)
	if !ok {
		return Run{}, ErrNotFound
	}
	row, err := store.New(q).GetImportRun(ctx, store.GetImportRunParams{
		ID: pgID, Module: scope.Module, ImportType: scope.ImportType, OwnerAccountID: scope.OwnerAccountID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, err
	}
	return fromRow(row), nil
}

// GetStatus is Get without the payload and the preview. The status poll uses it, so a poll
// every second never loads the rows.
func (s *Store) GetStatus(ctx context.Context, q store.DBTX, scope Scope, id string) (Run, error) {
	pgID, ok := parseID(id)
	if !ok {
		return Run{}, ErrNotFound
	}
	row, err := store.New(q).GetImportRunStatus(ctx, store.GetImportRunStatusParams{
		ID: pgID, Module: scope.Module, ImportType: scope.ImportType, OwnerAccountID: scope.OwnerAccountID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, err
	}
	return Run{
		ID: uuid.UUID(row.ID.Bytes).String(), Module: row.Module, ImportType: row.ImportType,
		OwnerAccountID: row.OwnerAccountID, State: row.State, Progress: int(row.Progress),
		TotalRows: int(row.TotalRows), ChunkTotal: int(row.ChunkTotal), ChunksDone: int(row.ChunksDone),
		Mode: row.Mode.String, PayloadHash: row.PayloadHash, Result: row.Result, FailedCode: row.FailedCode.String,
		ExpiresAt: row.ExpiresAt.Time, CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
	}, nil
}

// Enqueue moves previewed to queued. A module calls it in the same transaction as
// Jobs.InsertTx and the activity line (BR11). It returns ErrNotFound (scope), ErrNotPreviewed
// (another state, or a second execute), ErrExpired, or ErrNoValidRows (BR21). The read only
// picks the error: the conditional UPDATE decides, so two parallel calls give one winner.
func (s *Store) Enqueue(ctx context.Context, tx store.DBTX, scope Scope, id, mode string) (Run, error) {
	run, err := s.GetStatus(ctx, tx, scope, id)
	if err != nil {
		return Run{}, err
	}
	now := s.now()
	switch {
	case run.State != StatePreviewed:
		return Run{}, ErrNotPreviewed
	case !run.ExpiresAt.After(now):
		return Run{}, ErrExpired
	case run.TotalRows <= 0:
		return Run{}, ErrNoValidRows
	}
	pgID, _ := parseID(id)
	n, err := store.New(tx).EnqueueImportRun(ctx, store.EnqueueImportRunParams{
		Mode: pgtype.Text{String: mode, Valid: mode != ""}, Now: pgtype.Timestamptz{Time: now, Valid: true}, ID: pgID,
		Module: scope.Module, ImportType: scope.ImportType, OwnerAccountID: scope.OwnerAccountID,
	})
	if err != nil {
		return Run{}, err
	}
	if n == 0 {
		// The row can be gone: cleanup deleted the preview after the read. An unknown run is 404 (BR10).
		if _, err := s.GetStatus(ctx, tx, scope, id); err != nil {
			return Run{}, err
		}
		return Run{}, ErrNotPreviewed
	}
	run.State, run.Mode, run.UpdatedAt = StateQueued, mode, now
	return run, nil
}

// Start moves queued to active. A retry that finds active keeps it. It returns ErrNotQueued
// for a run in another state.
func (s *Store) Start(ctx context.Context, id string) error {
	return s.StartTx(ctx, s.db, id)
}

// StartTx is Start on a transaction of the caller, so a module can move its own summary row to active in the same
// transaction (leave adjustment upload).
func (s *Store) StartTx(ctx context.Context, tx store.DBTX, id string) error {
	pgID, ok := parseID(id)
	if !ok {
		return ErrNotFound
	}
	n, err := store.New(tx).StartImportRun(ctx, store.StartImportRunParams{
		ID: pgID, Now: pgtype.Timestamptz{Time: s.now(), Valid: true},
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotQueued
	}
	return nil
}

// AdvanceTx records that chunk number `done` (1-based) is written. It runs in the chunk
// transaction (BR13). Progress is done of total, rounded to the nearest percent. It returns
// ErrChunkConflict when the run is not at chunk done-1 and active, so a second worker or a
// replay rolls back its chunk.
func (s *Store) AdvanceTx(ctx context.Context, tx store.DBTX, id string, done, total int) error {
	pgID, ok := parseID(id)
	if !ok {
		return ErrNotFound
	}
	n, err := store.New(tx).AdvanceImportRun(ctx, store.AdvanceImportRunParams{
		ChunksDone: clampInt32(done), Progress: int16(progressOf(done, total)), //nolint:gosec // progressOf returns 0 to 100
		Now: pgtype.Timestamptz{Time: s.now(), Valid: true}, ID: pgID,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrChunkConflict
	}
	return nil
}

// SavePartialTx stores a partial result on an active run. It runs in the chunk transaction, so the partial result and
// the chunk commit together. A retry after the commit reads it with Get. Fail clears it, Complete replaces it, and a
// status reader shows `result` only for a completed run. It returns ErrNotActive for a run in another state.
func (s *Store) SavePartialTx(ctx context.Context, tx store.DBTX, id string, partial json.RawMessage) error {
	pgID, ok := parseID(id)
	if !ok {
		return ErrNotFound
	}
	n, err := store.New(tx).SavePartialImportRun(ctx, store.SavePartialImportRunParams{
		Result: partial, Now: pgtype.Timestamptz{Time: s.now(), Valid: true}, ID: pgID,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotActive
	}
	return nil
}

// Complete moves active to completed with progress 100, stores the result, and clears the
// payload (BR15). It returns ErrNotActive for a run in another state.
func (s *Store) Complete(ctx context.Context, id string, result json.RawMessage) error {
	return s.CompleteTx(ctx, s.db, id, result)
}

// CompleteTx is Complete on a transaction of the caller, so a module can commit a side effect of the finished import
// with the state (JobSpec.FinishTx).
func (s *Store) CompleteTx(ctx context.Context, tx store.DBTX, id string, result json.RawMessage) error {
	pgID, ok := parseID(id)
	if !ok {
		return ErrNotFound
	}
	if len(result) == 0 {
		result = json.RawMessage(`{}`)
	}
	n, err := store.New(tx).CompleteImportRun(ctx, store.CompleteImportRunParams{
		Result: result, Now: pgtype.Timestamptz{Time: s.now(), Valid: true}, ID: pgID,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotActive
	}
	return nil
}

// Fail moves queued or active to failed with a fixed code and clears the payload (BR14,
// BR15). Only FailedInvalidPayload and FailedInternal are stored; any other code is stored
// as FailedInternal. A run that is already final stays as it is, and Fail returns nil.
func (s *Store) Fail(ctx context.Context, id, code string) error {
	pgID, ok := parseID(id)
	if !ok {
		return ErrNotFound
	}
	// The code reaches the client in the status body. Only the two fixed codes pass; any other
	// value, such as an error text, becomes INTERNAL (E04).
	if code != FailedInvalidPayload {
		code = FailedInternal
	}
	_, err := store.New(s.db).FailImportRun(ctx, store.FailImportRunParams{
		FailedCode: code, Now: pgtype.Timestamptz{Time: s.now(), Valid: true}, ID: pgID,
	})
	return err
}

// DeleteExpiredPreviews deletes one batch of previewed runs past their expiry (BR16). It
// returns the number deleted.
func (s *Store) DeleteExpiredPreviews(ctx context.Context, batch int) (int64, error) {
	return store.New(s.db).DeleteExpiredImportPreviews(ctx, store.DeleteExpiredImportPreviewsParams{
		Now: pgtype.Timestamptz{Time: s.now(), Valid: true}, Batch: clampInt32(batch),
	})
}

// DeleteFinishedRuns deletes one batch of completed or failed runs older than
// FinishedRetention (BR16). It returns the number deleted.
func (s *Store) DeleteFinishedRuns(ctx context.Context, batch int) (int64, error) {
	return store.New(s.db).DeleteFinishedImportRuns(ctx, store.DeleteFinishedImportRunsParams{
		Cutoff: pgtype.Timestamptz{Time: s.now().Add(-FinishedRetention), Valid: true}, Batch: clampInt32(batch),
	})
}

// clampInt32 narrows an int to the int32 of the table columns without wrapping.
func clampInt32(n int) int32 {
	switch {
	case n > math.MaxInt32:
		return math.MaxInt32
	case n < math.MinInt32:
		return math.MinInt32
	}
	return int32(n) //nolint:gosec // bounded by the checks above
}

// progressOf is done of total as a whole percent, rounded half up: 1 of 3 is 33, 2 of 3 is 67.
func progressOf(done, total int) int {
	if total <= 0 || done <= 0 {
		return 0
	}
	if done >= total {
		return 100
	}
	// 0 < done < total. The product done*200 can pass the int range for a huge input (D12), so
	// compute (done*200 + total) / (2*total) in 128 bits. The result is below 100, so Div64 never panics.
	hi, lo := bits.Mul64(uint64(done), 200)       //nolint:gosec // done > 0
	lo, carry := bits.Add64(lo, uint64(total), 0) //nolint:gosec // total > 0
	hi += carry
	q, _ := bits.Div64(hi, lo, 2*uint64(total)) //nolint:gosec // total > 0, 2*total fits in uint64
	return int(q)                               //nolint:gosec // q is at most 100
}

func parseID(id string) (pgtype.UUID, bool) {
	u, err := uuid.Parse(id)
	if err != nil {
		return pgtype.UUID{}, false
	}
	return pgtype.UUID{Bytes: u, Valid: true}, true
}

func fromRow(r store.ImportRun) Run {
	return Run{
		ID: uuid.UUID(r.ID.Bytes).String(), Module: r.Module, ImportType: r.ImportType,
		OwnerAccountID: r.OwnerAccountID, State: r.State, Progress: int(r.Progress),
		TotalRows: int(r.TotalRows), ChunkTotal: int(r.ChunkTotal), ChunksDone: int(r.ChunksDone),
		Mode: r.Mode.String, PayloadHash: r.PayloadHash, Preview: r.Preview, Payload: r.Payload,
		Result: r.Result, FailedCode: r.FailedCode.String,
		ExpiresAt: r.ExpiresAt.Time, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
	}
}
