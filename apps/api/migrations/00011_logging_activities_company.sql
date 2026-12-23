-- +goose Up
-- Company access scope in activity-log (docs/modules/activity-log/data.md, "Table changes"). Schema only: one
-- nullable column. The index is a separate file because it needs CREATE INDEX CONCURRENTLY (00012). No backfill (A1):
-- an old row stays untagged and only the all-companies reader sees it.
-- "company_id" is TEXT, the type of "companies"."id". NULL means "no company" (BR-L2). No default, so ADD COLUMN is
-- a metadata-only change. No foreign key and no CHECK (data.md, Data rules): a foreign key would block the delete of a
-- company for 365 days, and the server writes the value.
ALTER TABLE "logging_activities" ADD COLUMN "company_id" TEXT;

-- +goose Down
-- Drops the tag column. The log rows stay; only the company tag is lost.
ALTER TABLE "logging_activities" DROP COLUMN IF EXISTS "company_id";
