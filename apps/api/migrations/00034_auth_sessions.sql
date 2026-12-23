-- +goose Up
-- Device sessions (docs/modules/auth/data.md → Device sessions; plan docs/plans/2026-12-23-session-persistence.md T4).
-- Additive: one new table and one nullable column. It drops nothing, so an old API instance still runs on it.
-- Re-runnable (data.md → Rollback): every statement is IF NOT EXISTS or ON CONFLICT DO NOTHING, and a reconcile
-- statement follows the backfill. A roll-forward after a rollback therefore needs no manual step.
-- Times of auth_sessions are TIMESTAMPTZ(3), as in 00005. Times of refresh_tokens are UTC TIMESTAMP(3) (00001):
-- the backfill converts them with AT TIME ZONE 'UTC'.
-- Delete strategy (D11): status (ended_at) while live or in the retention window; the cleanup job hard-deletes a row 30 days
-- after ended_at (SP-BR21).
CREATE TABLE IF NOT EXISTS "auth_sessions" (
    "id" TEXT NOT NULL,
    "account_id" TEXT NOT NULL,
    "family_id" TEXT NOT NULL,
    "started_at" TIMESTAMPTZ(3) NOT NULL,
    "last_seen_at" TIMESTAMPTZ(3) NOT NULL,
    "absolute_expires_at" TIMESTAMPTZ(3) NOT NULL,
    "reauth_at" TIMESTAMPTZ(3),
    "device_label" TEXT NOT NULL,
    "user_agent" TEXT,
    "ip" TEXT,
    "last_ip" TEXT,
    "ended_at" TIMESTAMPTZ(3),
    "end_reason" TEXT,

    CONSTRAINT "auth_sessions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "auth_sessions_family_id_key" UNIQUE ("family_id"),
    CONSTRAINT "auth_sessions_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    -- ROLE_CHANGED is not a reason: a role change keeps the session (user answer Q3, SP-BR11).
    CONSTRAINT "auth_sessions_end_reason_check" CHECK ("end_reason" IS NULL OR "end_reason" IN
        ('LOGOUT', 'IDLE', 'ABSOLUTE', 'REUSE', 'PASSWORD_CHANGED', 'ACCOUNT_INACTIVE', 'ADMIN_RESET', 'REMOTE', 'UNKNOWN')),
    CONSTRAINT "auth_sessions_ended_pair_check" CHECK (("ended_at" IS NULL) = ("end_reason" IS NULL)),
    CONSTRAINT "auth_sessions_absolute_after_start_check" CHECK ("absolute_expires_at" > "started_at"),
    CONSTRAINT "auth_sessions_device_label_len_check" CHECK (char_length("device_label") <= 80),
    CONSTRAINT "auth_sessions_user_agent_len_check" CHECK ("user_agent" IS NULL OR char_length("user_agent") <= 500),
    CONSTRAINT "auth_sessions_ip_len_check" CHECK ("ip" IS NULL OR char_length("ip") <= 45),
    CONSTRAINT "auth_sessions_last_ip_len_check" CHECK ("last_ip" IS NULL OR char_length("last_ip") <= 45)
);

-- The list reads the live sessions of one account, newest first; the FK column needs its own index (D02).
CREATE INDEX IF NOT EXISTS "auth_sessions_account_id_started_at_idx" ON "auth_sessions" ("account_id", "started_at" DESC);

-- The cleanup job reads ended sessions by age and marks expired ones that nobody refreshed again.
CREATE INDEX IF NOT EXISTS "auth_sessions_ended_at_idx" ON "auth_sessions" ("ended_at");

-- The grace rule (SP-BR6) compares sha256(attemptId) of the retry with this hash of the replacement row.
-- A login row and a row made by an old API instance keep null. The check allows only a 64-character lower-case hex digest.
-- The constraint sits inside the column clause, so a second run skips both.
ALTER TABLE "refresh_tokens"
    ADD COLUMN IF NOT EXISTS "rotation_attempt_hash" TEXT
    CONSTRAINT "refresh_tokens_rotation_attempt_hash_check" CHECK ("rotation_attempt_hash" IS NULL OR "rotation_attempt_hash" ~ '^[0-9a-f]{64}$');

-- Backfill: one session per live family (a refresh row with revoked_at null and expires_at in the future).
-- A family with no live row gets none. started_at is the earliest row, last_seen_at the latest row, and the
-- absolute end is started_at + 90 days. 90 is the maximum of auth.session_absolute_days (user answer Q1); the
-- catalog sync has not written a version of that sensitive key at migration time, so the code default applies.
-- A family older than 90 days gets an absolute end in the past and ends at its next refresh (plan N2).
-- Rows that exist from before OI3 hold the user agent of the BFF HTTP client, not of a browser, so the label is the
-- unknown label; the real label starts with the next sign-in.
INSERT INTO "auth_sessions" ("id", "account_id", "family_id", "started_at", "last_seen_at", "absolute_expires_at",
                             "device_label", "user_agent", "ip", "last_ip")
SELECT gen_random_uuid()::text,
       f."account_id",
       f."family_id",
       f."started_at",
       f."last_seen_at",
       GREATEST(f."started_at" + interval '90 days', f."started_at" + interval '1 millisecond'),
       'Perangkat tidak dikenal',
       latest."user_agent",
       latest."ip",
       latest."ip"
FROM (
    SELECT r."family_id",
           min(r."account_id") AS "account_id",
           min(r."created_at") AT TIME ZONE 'UTC' AS "started_at",
           max(r."created_at") AT TIME ZONE 'UTC' AS "last_seen_at"
    FROM "refresh_tokens" r
    GROUP BY r."family_id"
    HAVING bool_or(r."revoked_at" IS NULL AND r."expires_at" > (now() AT TIME ZONE 'UTC'))
) f
JOIN LATERAL (
    SELECT r2."user_agent", r2."ip"
    FROM "refresh_tokens" r2
    WHERE r2."family_id" = f."family_id"
    ORDER BY r2."created_at" DESC, r2."id" DESC
    LIMIT 1
) latest ON true
ON CONFLICT ("family_id") DO NOTHING;

-- Reconcile (a): a session that the table shows live, but whose family has no live refresh row, ended while the new build
-- was not running (a rollback window). Mark it ended. The refresh rows are the authority (ADR 0010). The reason comes from
-- the rows where they say it: a family with no revoked row ended by the idle limit (IDLE). A revoked row does not say
-- why the family ended (logout, reuse, or a reset), so the reason is UNKNOWN, never a guessed LOGOUT.
-- The insert of a row for a live family without one (b) is the backfill above; it runs first.
UPDATE "auth_sessions" s
SET "ended_at" = now(),
    "end_reason" = CASE
        WHEN EXISTS (SELECT 1 FROM "refresh_tokens" r WHERE r."family_id" = s."family_id" AND r."revoked_at" IS NOT NULL)
        THEN 'UNKNOWN' ELSE 'IDLE' END
WHERE s."ended_at" IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM "refresh_tokens" r
    WHERE r."family_id" = s."family_id"
      AND r."revoked_at" IS NULL
      AND r."expires_at" > (now() AT TIME ZONE 'UTC')
  );

-- +goose Down
-- A rollback never drops the schema while sessions exist (data.md → Rollback rule). Use a new migration to clean up after at least
-- 30 days on the old build. With an empty table this Down step is a plain DROP.
-- +goose StatementBegin
DO $$
DECLARE
  n bigint := 0;
BEGIN
  IF to_regclass('auth_sessions') IS NOT NULL THEN
    EXECUTE 'SELECT count(*) FROM auth_sessions' INTO n;
  END IF;
  IF n > 0 THEN
    RAISE EXCEPTION 'auth_sessions still holds rows: the schema stays on a rollback (data.md Rollback)';
  END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE IF EXISTS "auth_sessions";
ALTER TABLE "refresh_tokens" DROP COLUMN IF EXISTS "rotation_attempt_hash";
