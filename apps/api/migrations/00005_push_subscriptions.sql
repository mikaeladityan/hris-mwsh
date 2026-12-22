-- +goose Up
-- Web Push subscriptions (docs/modules/notification/data.md → Web Push data; BR36, BR38, BR39, BR48).
-- Creates one table. It changes no existing table and drops nothing.
-- Delete strategy (D11): hard delete. The account delete removes the rows by the cascade.
-- "updated_at" keeps no database default, as in 00001 and 00003: a query sets it.
-- Ids are TEXT with a UUID default, as in 00003. Times are TIMESTAMPTZ(3).
-- The device cap of 10 per account (BR39) is a service check under an advisory lock, not a constraint.
CREATE TABLE "push_subscriptions" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "account_id" TEXT NOT NULL,
    "endpoint" TEXT NOT NULL,
    "endpoint_hash" VARCHAR(64) NOT NULL,
    "p256dh" VARCHAR(87) NOT NULL,
    "auth" VARCHAR(22) NOT NULL,
    "vapid_key_id" VARCHAR(64) NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "push_subscriptions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "push_subscriptions_endpoint_hash_key" UNIQUE ("endpoint_hash"),
    CONSTRAINT "push_subscriptions_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "push_subscriptions_endpoint_hash_check" CHECK ("endpoint_hash" = encode(sha256(convert_to("endpoint", 'UTF8')), 'hex')),
    CONSTRAINT "push_subscriptions_endpoint_check" CHECK ("endpoint" ~ '^https://' AND char_length("endpoint") <= 2048),
    CONSTRAINT "push_subscriptions_keys_length_check" CHECK (char_length("p256dh") = 87 AND char_length("auth") = 22)
);

-- Fan-out of one notification and the device count of one account. The FK column needs its own index (D02).
CREATE INDEX "push_subscriptions_account_id_idx" ON "push_subscriptions" ("account_id");

-- +goose Down
DROP TABLE IF EXISTS "push_subscriptions";
