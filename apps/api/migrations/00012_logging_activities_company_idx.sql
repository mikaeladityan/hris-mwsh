-- +goose NO TRANSACTION
-- +goose Up
-- Index of the scoped log reader (docs/modules/activity-log/data.md, "Table changes" and "Index build"):
-- (company_id, created_at DESC, id DESC) serves the top-N-per-company read. CONCURRENTLY cannot run in a
-- transaction, so this file is NO TRANSACTION and holds one statement. IF NOT EXISTS makes a rerun after a failed
-- build safe; drop an INVALID index of this name first.
CREATE INDEX CONCURRENTLY IF NOT EXISTS "logging_activities_company_created_idx"
    ON "logging_activities" ("company_id", "created_at" DESC, "id" DESC);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS "logging_activities_company_created_idx";
