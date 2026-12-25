-- +goose Up
-- Account links (docs/modules/auth/data.md → Account links; plan docs/plans/2026-12-24-account-activation.md T7).
-- Additive: one new table, one nullable column, one trigger, and one CHECK. It drops nothing, so an old API
-- instance still runs on it. auth_sessions is not touched: the redeem ends sessions with the existing ADMIN_RESET (A12).
-- Re-runnable (data.md → Rollback): every statement is IF NOT EXISTS, OR REPLACE, or preceded by a DROP IF EXISTS.
-- Delete strategy (D11): status columns (used_at, voided_at) while the row is live or in the window; the cleanup
-- job hard-deletes a row 30 days after COALESCE(used_at, voided_at, expires_at). A live row is never deleted.
-- Times are TIMESTAMPTZ(3), as in 00034. The Postgres clock is the only clock (data.md → Data rules).
-- The row never holds the token, only its SHA-256 (32 bytes).
CREATE TABLE IF NOT EXISTS "account_links" (
    "id" TEXT NOT NULL,
    "account_id" TEXT NOT NULL,
    "purpose" TEXT NOT NULL,
    "token_hash" BYTEA NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT clock_timestamp(),
    "expires_at" TIMESTAMPTZ(3) NOT NULL,
    "used_at" TIMESTAMPTZ(3),
    "voided_at" TIMESTAMPTZ(3),
    "void_reason" TEXT,
    "issued_by_account_id" TEXT,
    "issued_by_name" TEXT NOT NULL,

    CONSTRAINT "account_links_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "account_links_token_hash_key" UNIQUE ("token_hash"),
    CONSTRAINT "account_links_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    -- The issuer account may be deleted later: the link stays and the snapshot issued_by_name keeps the audit name.
    CONSTRAINT "account_links_issued_by_account_id_fkey" FOREIGN KEY ("issued_by_account_id") REFERENCES "accounts"("id") ON DELETE SET NULL ON UPDATE CASCADE,
    CONSTRAINT "account_links_purpose_check" CHECK ("purpose" IN ('ACTIVATE', 'RESET')),
    CONSTRAINT "account_links_token_hash_len_check" CHECK (octet_length("token_hash") = 32),
    CONSTRAINT "account_links_expires_after_created_check" CHECK ("expires_at" > "created_at"),
    CONSTRAINT "account_links_used_or_voided_check" CHECK ("used_at" IS NULL OR "voided_at" IS NULL),
    -- void_reason is set exactly when voided_at is set.
    CONSTRAINT "account_links_void_reason_check" CHECK (
        ("voided_at" IS NULL AND "void_reason" IS NULL)
        OR ("voided_at" IS NOT NULL AND "void_reason" IN ('REPLACED', 'CANCELLED', 'ACCOUNT_ENDED', 'PASSWORD_SET'))),
    CONSTRAINT "account_links_issued_by_name_len_check" CHECK (char_length("issued_by_name") BETWEEN 1 AND 200)
);

-- One live link per account (AA-BR5). The index covers unused and unvoided rows whatever their expiry,
-- so the issue statement voids an expired row before it inserts (data.md → Data rules, Live link).
CREATE UNIQUE INDEX IF NOT EXISTS "account_links_one_live_idx" ON "account_links" ("account_id")
    WHERE "used_at" IS NULL AND "voided_at" IS NULL;

-- The state read and the history list read the links of one account, newest first. This also serves the FK column (D02).
CREATE INDEX IF NOT EXISTS "account_links_account_id_created_at_idx" ON "account_links" ("account_id", "created_at" DESC);

-- The issuer FK column needs its own index for the SET NULL cascade (D02). Partial: most rows keep an issuer.
CREATE INDEX IF NOT EXISTS "account_links_issued_by_account_id_idx" ON "account_links" ("issued_by_account_id")
    WHERE "issued_by_account_id" IS NOT NULL;

-- The cleanup job deletes by the end time of the row.
CREATE INDEX IF NOT EXISTS "account_links_end_at_idx" ON "account_links" ((COALESCE("used_at", "voided_at", "expires_at")));

-- The time the owner first set a password. Null while the account waits. Nullable with no default, so every existing
-- insert (seed, tests, the User menu, accountadmin) still works.
ALTER TABLE "accounts" ADD COLUMN IF NOT EXISTS "activated_at" TIMESTAMPTZ(3);

-- An old API instance cannot insert or update an account between the backfill, the trigger, and the CHECK: goose runs the
-- file in one transaction, so the lock holds until commit. The table is small, so the lock is short.
LOCK TABLE "accounts" IN SHARE ROW EXCLUSIVE MODE;

-- Backfill, before the trigger and the CHECK exist: an account with the flag off has set a password of its own.
-- accounts.created_at is a UTC TIMESTAMP(3) (00001), so the conversion names the zone. An account with the flag on stays null.
UPDATE "accounts" SET "activated_at" = "created_at" AT TIME ZONE 'UTC'
WHERE NOT "must_change_password" AND "activated_at" IS NULL;

-- Guard: an insert or update that leaves the flag off and activated_at null sets activated_at. This keeps an old API
-- instance safe during the rollout (its change-password route clears the flag and writes no activated_at) and makes
-- the CHECK below impossible to break.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION accounts_activated_at_guard() RETURNS trigger AS $$
BEGIN
    IF NOT NEW."must_change_password" AND NEW."activated_at" IS NULL THEN
        NEW."activated_at" := now();
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS "accounts_activated_at_guard" ON "accounts";
CREATE TRIGGER "accounts_activated_at_guard"
    BEFORE INSERT OR UPDATE ON "accounts"
    FOR EACH ROW EXECUTE FUNCTION accounts_activated_at_guard();

-- An account that needs a first password has no activation time only while the flag is on.
ALTER TABLE "accounts" DROP CONSTRAINT IF EXISTS "accounts_activated_at_check";
ALTER TABLE "accounts" ADD CONSTRAINT "accounts_activated_at_check"
    CHECK ("must_change_password" OR "activated_at" IS NOT NULL);

-- +goose Down
-- Loses the link rows and the activation times, and nothing else.
ALTER TABLE "accounts" DROP CONSTRAINT IF EXISTS "accounts_activated_at_check";
DROP TRIGGER IF EXISTS "accounts_activated_at_guard" ON "accounts";
DROP FUNCTION IF EXISTS accounts_activated_at_guard();
ALTER TABLE "accounts" DROP COLUMN IF EXISTS "activated_at";
DROP TABLE IF EXISTS "account_links";
