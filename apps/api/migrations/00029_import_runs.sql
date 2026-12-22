-- +goose Up
-- Import runs of the shared CSV import platform (docs/modules/import-platform/data.md; BR10 to BR16, BR21, BR24).
-- Creates one table. It changes no existing table and drops nothing. Its one foreign key points to accounts (owner).
-- Delete strategy (D11): hard delete by the daily cleanup job (expired previews, finished runs older than 7 days).
-- "updated_at" keeps no database default, as in 00001 and 00003: a query sets it.
-- Times are TIMESTAMPTZ(3), as in 00005. The id is a UUID made by the API: it is the import_id and the job unique key.
-- State is TEXT with a named CHECK (data.md), so a new state needs no ALTER TYPE.
CREATE TABLE "import_runs" (
    "id" UUID NOT NULL,
    "module" TEXT NOT NULL,
    "import_type" TEXT NOT NULL,
    "owner_account_id" TEXT NOT NULL,
    "state" TEXT NOT NULL,
    "progress" SMALLINT NOT NULL DEFAULT 0,
    "total_rows" INTEGER NOT NULL,
    "chunk_total" INTEGER NOT NULL,
    "chunks_done" INTEGER NOT NULL DEFAULT 0,
    "mode" TEXT,
    "payload_hash" TEXT NOT NULL,
    "preview" JSONB NOT NULL,
    "payload" JSONB,
    "result" JSONB,
    "failed_code" TEXT,
    "expires_at" TIMESTAMPTZ(3) NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "import_runs_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "import_runs_owner_account_id_fkey" FOREIGN KEY ("owner_account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "import_runs_module_type_check" CHECK ("module" <> '' AND "import_type" <> ''),
    CONSTRAINT "import_runs_state_check" CHECK ("state" IN ('previewed', 'queued', 'active', 'completed', 'failed')),
    CONSTRAINT "import_runs_progress_check" CHECK ("progress" BETWEEN 0 AND 100),
    CONSTRAINT "import_runs_total_rows_check" CHECK ("total_rows" >= 0),
    CONSTRAINT "import_runs_chunks_check" CHECK ("chunk_total" >= 1 AND "chunks_done" >= 0 AND "chunks_done" <= "chunk_total"),
    CONSTRAINT "import_runs_payload_state_check" CHECK ("state" IN ('previewed', 'queued', 'active') OR "payload" IS NULL),
    CONSTRAINT "import_runs_failed_code_check" CHECK (("state" = 'failed') = ("failed_code" IS NOT NULL))
);

-- The owner is the account id, never the email: an email can change and a later account can take it (S05, BR10).
-- The FK column needs its own index (D02); it also serves the owner list, newest first.
CREATE INDEX "import_runs_owner_account_id_created_at_idx" ON "import_runs" ("owner_account_id", "created_at" DESC);

-- The cleanup job reads runs by state and age. A run is read by primary key plus the owner check (data.md).
CREATE INDEX "import_runs_state_updated_at_idx" ON "import_runs" ("state", "updated_at");

-- +goose Down
DROP TABLE IF EXISTS "import_runs";
