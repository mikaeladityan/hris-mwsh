-- Queries of the import run record (docs/modules/import-platform/data.md). Every query takes the DBTX of the
-- caller, so a module can run them in its own transaction. A move of the state is one conditional UPDATE (D03):
-- a move that matches no row is a conflict, never a lost update. Times come from the Go clock of the Store, so a
-- test can set them.

-- name: CreateImportRun :one
-- Creates a previewed run. The payload may be null (a preview with no valid row).
INSERT INTO import_runs (
    id, module, import_type, owner_account_id, state,
    total_rows, chunk_total, payload_hash, preview, payload, expires_at, updated_at
) VALUES (
    sqlc.arg(id)::uuid, sqlc.arg(module)::text, sqlc.arg(import_type)::text, sqlc.arg(owner_account_id)::text, 'previewed',
    sqlc.arg(total_rows)::int, sqlc.arg(chunk_total)::int, sqlc.arg(payload_hash)::text, sqlc.arg(preview)::jsonb,
    sqlc.narg(payload)::jsonb, sqlc.arg(expires_at)::timestamptz, sqlc.arg(now)::timestamptz
)
RETURNING *;

-- name: GetImportRun :one
-- The full row, with the payload: for the worker and for execute. The scope is the owner, the module, and the
-- import type (BR10, S05). Another scope gives no row.
SELECT * FROM import_runs
WHERE id = sqlc.arg(id)::uuid
  AND module = sqlc.arg(module)::text
  AND import_type = sqlc.arg(import_type)::text
  AND owner_account_id = sqlc.arg(owner_account_id)::text;

-- name: GetImportRunStatus :one
-- The status poll reads this every second, so it never loads the payload or the preview.
SELECT id, module, import_type, owner_account_id, state, progress, total_rows, chunk_total, chunks_done,
       mode, payload_hash, result, failed_code, expires_at, created_at, updated_at
FROM import_runs
WHERE id = sqlc.arg(id)::uuid
  AND module = sqlc.arg(module)::text
  AND import_type = sqlc.arg(import_type)::text
  AND owner_account_id = sqlc.arg(owner_account_id)::text;

-- name: EnqueueImportRun :execrows
-- previewed to queued. It matches no row when the run left the previewed state, is expired, or has no valid row.
UPDATE import_runs
SET state = 'queued', mode = sqlc.narg(mode)::text, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::uuid
  AND module = sqlc.arg(module)::text
  AND import_type = sqlc.arg(import_type)::text
  AND owner_account_id = sqlc.arg(owner_account_id)::text
  AND state = 'previewed'
  AND expires_at > sqlc.arg(now)::timestamptz
  AND total_rows > 0;

-- name: StartImportRun :execrows
-- queued to active. A retry that finds active keeps it. A finished run matches no row.
UPDATE import_runs
SET state = 'active', updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::uuid AND state IN ('queued', 'active');

-- name: AdvanceImportRun :execrows
-- One chunk done, in the chunk transaction. It matches only the next chunk (done - 1), so a second worker on the
-- same run, or a replayed chunk, matches no row and its transaction rolls back (BR13).
UPDATE import_runs
SET chunks_done = sqlc.arg(chunks_done)::int, progress = sqlc.arg(progress)::smallint, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::uuid
  AND state = 'active'
  AND chunks_done = sqlc.arg(chunks_done)::int - 1;

-- name: SavePartialImportRun :execrows
-- A partial result of an active run, in the chunk transaction: a module keeps there what a retry after the commit
-- needs (for example the id of a row that the chunk made). Complete replaces it with the final result.
UPDATE import_runs
SET result = sqlc.arg(result)::jsonb, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::uuid AND state = 'active';

-- name: CompleteImportRun :execrows
-- active to completed, only when every chunk is written (BR12, BR13). The payload goes away (BR15).
UPDATE import_runs
SET state = 'completed', progress = 100, result = sqlc.arg(result)::jsonb, payload = NULL, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::uuid AND state = 'active' AND chunks_done = chunk_total;

-- name: FailImportRun :execrows
-- queued or active to failed, with a fixed code. The payload goes away (BR15). A run that is already final stays.
UPDATE import_runs
SET state = 'failed', failed_code = sqlc.arg(failed_code)::text, payload = NULL, result = NULL, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::uuid AND state IN ('queued', 'active');

-- name: DeleteExpiredImportPreviews :execrows
-- Cleanup (BR16): one batch of previews that passed expires_at. The outer WHERE repeats the state and the expiry:
-- an Enqueue transaction that is still open can move a selected run to queued. The DELETE waits on its row lock,
-- and after the commit only the outer condition is checked again, so it must not match a queued run (D03).
DELETE FROM import_runs
WHERE id IN (
    SELECT r.id FROM import_runs r
    WHERE r.state = 'previewed' AND r.expires_at < sqlc.arg(now)::timestamptz
    ORDER BY r.expires_at
    LIMIT sqlc.arg(batch)::int
)
  AND state = 'previewed'
  AND expires_at < sqlc.arg(now)::timestamptz;

-- name: DeleteFinishedImportRuns :execrows
-- Cleanup (BR16): one batch of finished runs that were last updated before the cutoff.
DELETE FROM import_runs
WHERE id IN (
    SELECT r.id FROM import_runs r
    WHERE r.state IN ('completed', 'failed') AND r.updated_at < sqlc.arg(cutoff)::timestamptz
    ORDER BY r.updated_at
    LIMIT sqlc.arg(batch)::int
);
