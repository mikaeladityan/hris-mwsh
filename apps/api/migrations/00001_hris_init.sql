-- +goose Up
-- HRIS baseline for the Go API (ADR 0031 §5, ASSUMPTION A3). It recreates the schema of the Prisma
-- migration 20261221000000_hris_init without change: the same tables, types, indexes, foreign keys,
-- the pg_trgm extension, and the trigger accounts_sessions_revoked_at_monotonic.
-- "updated_at" keeps no database default, as in Prisma: a query sets it.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE SCHEMA IF NOT EXISTS "public";

CREATE TYPE "STATUS" AS ENUM ('PENDING', 'ACTIVE', 'SUSPENDED');

CREATE TYPE "LogActivities" AS ENUM ('CREATE', 'UPDATE', 'DELETE', 'CLEAN', 'LOGIN', 'LOGOUT');

CREATE TYPE "NotificationType" AS ENUM ('GENERAL');

CREATE TABLE "divisions" (
    "id" TEXT NOT NULL,
    "name" VARCHAR(100) NOT NULL,
    "slug" VARCHAR(100) NOT NULL,
    "parent_id" TEXT,
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_at" TIMESTAMP(3) NOT NULL,
    "deleted_at" TIMESTAMP(3),

    CONSTRAINT "divisions_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "positions" (
    "id" TEXT NOT NULL,
    "name" VARCHAR(100) NOT NULL,
    "slug" VARCHAR(100) NOT NULL,
    "rank" INTEGER,
    "is_cross_division" BOOLEAN NOT NULL DEFAULT false,
    "is_system" BOOLEAN NOT NULL DEFAULT false,
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_at" TIMESTAMP(3) NOT NULL,

    CONSTRAINT "positions_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "roles" (
    "id" TEXT NOT NULL,
    "slug" VARCHAR(200) NOT NULL,
    "division_id" TEXT NOT NULL,
    "position_id" TEXT NOT NULL,
    "permissions" TEXT[],
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_at" TIMESTAMP(3) NOT NULL,

    CONSTRAINT "roles_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "accounts" (
    "id" TEXT NOT NULL,
    "email" VARCHAR(100) NOT NULL,
    "password" TEXT NOT NULL,
    "status" "STATUS" NOT NULL DEFAULT 'PENDING',
    "role_id" TEXT NOT NULL,
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_at" TIMESTAMP(3) NOT NULL,
    "sessions_revoked_at" TIMESTAMPTZ(3),

    CONSTRAINT "accounts_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "act_as_grant_divisions" (
    "account_id" TEXT NOT NULL,
    "division_id" TEXT NOT NULL,
    "granted_by" VARCHAR(100) NOT NULL,
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "act_as_grant_divisions_pkey" PRIMARY KEY ("account_id","division_id")
);

CREATE TABLE "users" (
    "id" TEXT NOT NULL,
    "account_id" TEXT NOT NULL,
    "first_name" VARCHAR(100) NOT NULL,
    "last_name" VARCHAR(100),
    "photo" TEXT,
    "phone" VARCHAR(20),
    "whatsapp" VARCHAR(20),
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_at" TIMESTAMP(3) NOT NULL,
    "deleted_at" TIMESTAMP(3),

    CONSTRAINT "users_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "addresses" (
    "id" TEXT NOT NULL,
    "user_id" TEXT NOT NULL,
    "label" VARCHAR(100) NOT NULL,
    "street" VARCHAR(255) NOT NULL,
    "city" VARCHAR(100) NOT NULL,
    "province" VARCHAR(100) NOT NULL,
    "postal_code" VARCHAR(10),
    "is_default" BOOLEAN NOT NULL DEFAULT false,
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_at" TIMESTAMP(3) NOT NULL,

    CONSTRAINT "addresses_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "user_signatures" (
    "id" TEXT NOT NULL,
    "user_id" TEXT NOT NULL,
    "file_key" VARCHAR(255) NOT NULL,
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "deactivated_at" TIMESTAMP(3),

    CONSTRAINT "user_signatures_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "refresh_tokens" (
    "id" TEXT NOT NULL,
    "jti" VARCHAR(64) NOT NULL,
    "family_id" VARCHAR(32) NOT NULL,
    "account_id" TEXT NOT NULL,
    "expires_at" TIMESTAMP(3) NOT NULL,
    "revoked_at" TIMESTAMP(3),
    "replaced_by_id" TEXT,
    "user_agent" VARCHAR(500),
    "ip" VARCHAR(45),
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "refresh_tokens_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "suspicious_activities" (
    "id" VARCHAR(255) NOT NULL,
    "ip" VARCHAR(100) NOT NULL,
    "user_agent" VARCHAR(255) NOT NULL,
    "reason" TEXT NOT NULL,
    "severity" VARCHAR(20),
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "suspicious_activities_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "logging_activities" (
    "id" SERIAL NOT NULL,
    "email" TEXT NOT NULL,
    "activity" "LogActivities" NOT NULL,
    "description" VARCHAR(255) NOT NULL,
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "logging_activities_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "notifications" (
    "id" TEXT NOT NULL,
    "slug" VARCHAR(255) NOT NULL,
    "account_id" TEXT NOT NULL,
    "type" "NotificationType" NOT NULL DEFAULT 'GENERAL',
    "title" VARCHAR(200) NOT NULL,
    "message" TEXT NOT NULL,
    "link" VARCHAR(500),
    "read_at" TIMESTAMP(3),
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "notifications_pkey" PRIMARY KEY ("id")
);

CREATE UNIQUE INDEX "divisions_slug_key" ON "divisions"("slug");
CREATE INDEX "divisions_parent_id_idx" ON "divisions"("parent_id");
CREATE INDEX "divisions_deleted_at_idx" ON "divisions"("deleted_at");

CREATE UNIQUE INDEX "positions_slug_key" ON "positions"("slug");
CREATE INDEX "positions_name_idx" ON "positions"("name");
CREATE INDEX "positions_rank_idx" ON "positions"("rank");

CREATE UNIQUE INDEX "roles_slug_key" ON "roles"("slug");
CREATE INDEX "roles_division_id_idx" ON "roles"("division_id");
CREATE INDEX "roles_position_id_idx" ON "roles"("position_id");
CREATE UNIQUE INDEX "roles_division_id_position_id_key" ON "roles"("division_id", "position_id");

CREATE UNIQUE INDEX "accounts_email_key" ON "accounts"("email");
CREATE INDEX "accounts_role_id_idx" ON "accounts"("role_id");
CREATE INDEX "accounts_email_status_idx" ON "accounts"("email", "status");

CREATE INDEX "act_as_grant_divisions_division_id_idx" ON "act_as_grant_divisions"("division_id");

CREATE UNIQUE INDEX "users_account_id_key" ON "users"("account_id");
CREATE INDEX "users_first_name_idx" ON "users"("first_name");
CREATE INDEX "users_first_name_last_name_idx" ON "users"("first_name", "last_name");
CREATE INDEX "users_deleted_at_idx" ON "users"("deleted_at");
CREATE INDEX "users_first_name_deleted_at_idx" ON "users"("first_name", "deleted_at");

CREATE INDEX "addresses_user_id_idx" ON "addresses"("user_id");
CREATE INDEX "addresses_user_id_is_default_idx" ON "addresses"("user_id", "is_default");

CREATE INDEX "user_signatures_user_id_created_at_idx" ON "user_signatures"("user_id", "created_at");
CREATE UNIQUE INDEX "user_signatures_one_active_per_user" ON "user_signatures"("user_id") WHERE (deactivated_at IS NULL);

CREATE UNIQUE INDEX "refresh_tokens_jti_key" ON "refresh_tokens"("jti");
CREATE INDEX "refresh_tokens_account_id_idx" ON "refresh_tokens"("account_id");
CREATE INDEX "refresh_tokens_family_id_idx" ON "refresh_tokens"("family_id");
CREATE INDEX "refresh_tokens_expires_at_idx" ON "refresh_tokens"("expires_at");

CREATE INDEX "suspicious_activities_ip_idx" ON "suspicious_activities"("ip");
CREATE INDEX "suspicious_activities_created_at_idx" ON "suspicious_activities"("created_at");

CREATE INDEX "logging_activities_email_activity_idx" ON "logging_activities"("email", "activity");
CREATE INDEX "logging_activities_created_at_idx" ON "logging_activities"("created_at");
CREATE INDEX "logging_activities_activity_created_at_idx" ON "logging_activities"("activity", "created_at");
CREATE INDEX "logging_activities_description_trgm_idx" ON "logging_activities" USING GIN ("description" gin_trgm_ops);
CREATE INDEX "logging_activities_email_trgm_idx" ON "logging_activities" USING GIN ("email" gin_trgm_ops);

CREATE UNIQUE INDEX "notifications_slug_key" ON "notifications"("slug");
CREATE INDEX "notifications_account_id_created_at_id_idx" ON "notifications"("account_id", "created_at" DESC, "id" DESC);

ALTER TABLE "divisions" ADD CONSTRAINT "divisions_parent_id_fkey" FOREIGN KEY ("parent_id") REFERENCES "divisions"("id") ON DELETE RESTRICT ON UPDATE CASCADE;
ALTER TABLE "roles" ADD CONSTRAINT "roles_division_id_fkey" FOREIGN KEY ("division_id") REFERENCES "divisions"("id") ON DELETE RESTRICT ON UPDATE CASCADE;
ALTER TABLE "roles" ADD CONSTRAINT "roles_position_id_fkey" FOREIGN KEY ("position_id") REFERENCES "positions"("id") ON DELETE RESTRICT ON UPDATE CASCADE;
ALTER TABLE "accounts" ADD CONSTRAINT "accounts_role_id_fkey" FOREIGN KEY ("role_id") REFERENCES "roles"("id") ON DELETE RESTRICT ON UPDATE CASCADE;
ALTER TABLE "act_as_grant_divisions" ADD CONSTRAINT "act_as_grant_divisions_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE;
ALTER TABLE "act_as_grant_divisions" ADD CONSTRAINT "act_as_grant_divisions_division_id_fkey" FOREIGN KEY ("division_id") REFERENCES "divisions"("id") ON DELETE CASCADE ON UPDATE CASCADE;
ALTER TABLE "users" ADD CONSTRAINT "users_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE;
ALTER TABLE "addresses" ADD CONSTRAINT "addresses_user_id_fkey" FOREIGN KEY ("user_id") REFERENCES "users"("id") ON DELETE CASCADE ON UPDATE CASCADE;
ALTER TABLE "user_signatures" ADD CONSTRAINT "user_signatures_user_id_fkey" FOREIGN KEY ("user_id") REFERENCES "users"("id") ON DELETE CASCADE ON UPDATE CASCADE;
ALTER TABLE "refresh_tokens" ADD CONSTRAINT "refresh_tokens_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE;
ALTER TABLE "notifications" ADD CONSTRAINT "notifications_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE;

-- A session revocation time only grows. GREATEST ignores nulls, so a null or an earlier
-- value never overwrites a later one. A CHECK cannot read the old row, so the rule is a trigger.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION "accounts_sessions_revoked_at_monotonic"() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  NEW."sessions_revoked_at" := GREATEST(OLD."sessions_revoked_at", NEW."sessions_revoked_at");
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "accounts_sessions_revoked_at_monotonic"
BEFORE UPDATE OF "sessions_revoked_at" ON "accounts"
FOR EACH ROW EXECUTE FUNCTION "accounts_sessions_revoked_at_monotonic"();

-- +goose Down
DROP TRIGGER IF EXISTS "accounts_sessions_revoked_at_monotonic" ON "accounts";
DROP FUNCTION IF EXISTS "accounts_sessions_revoked_at_monotonic"();

DROP TABLE IF EXISTS "notifications";
DROP TABLE IF EXISTS "logging_activities";
DROP TABLE IF EXISTS "suspicious_activities";
DROP TABLE IF EXISTS "refresh_tokens";
DROP TABLE IF EXISTS "user_signatures";
DROP TABLE IF EXISTS "addresses";
DROP TABLE IF EXISTS "users";
DROP TABLE IF EXISTS "act_as_grant_divisions";
DROP TABLE IF EXISTS "accounts";
DROP TABLE IF EXISTS "roles";
DROP TABLE IF EXISTS "positions";
DROP TABLE IF EXISTS "divisions";

DROP TYPE IF EXISTS "NotificationType";
DROP TYPE IF EXISTS "LogActivities";
DROP TYPE IF EXISTS "STATUS";

DROP EXTENSION IF EXISTS pg_trgm;
