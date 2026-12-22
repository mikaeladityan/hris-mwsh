-- name: Ping :one
-- Liveness check for the health route. It reads no table.
SELECT 1::int AS alive;

-- name: ReadAuthState :one
-- BR4, BR4a, BR5 of ADR 0010: one statement answers whether an access token may pass. Postgres is the
-- only authority, so no Redis entry takes part. `revoked` is true when the `iat` of the token is at or
-- before the revocation time of the account; a token without `iat` counts as issued at the epoch.
-- `family_live` is true when the token names no family, or when that family still has a row that is
-- neither revoked nor expired. `refresh_tokens.expires_at` is a `timestamp` without time zone and
-- holds the UTC wall clock, so it compares against `now()` in UTC.
SELECT a.status,
       COALESCE(COALESCE(sqlc.narg(issued_at)::timestamptz, 'epoch'::timestamptz) <= a.sessions_revoked_at, false)::boolean AS revoked,
       (sqlc.narg(family_id)::text IS NULL OR EXISTS (
           SELECT 1 FROM refresh_tokens r
           WHERE r.family_id = sqlc.narg(family_id)::text
             AND r.account_id = a.id
             AND r.revoked_at IS NULL
             AND r.expires_at > (now() AT TIME ZONE 'UTC')
       ))::boolean AS family_live
FROM accounts a
WHERE a.id = sqlc.arg(account_id);

-- name: GetAccountStatus :one
-- requireActive for a user who is not the token account (act-as: the target).
SELECT status FROM accounts WHERE id = $1;

-- name: ReadActAsActor :one
-- The actor of an act-as start: its status and Position (ADR 0007).
SELECT a.status, p.is_system, p.rank
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = $1;

-- name: ListActAsGrantDivisionIDs :many
SELECT division_id FROM act_as_grant_divisions WHERE account_id = $1;

-- name: ListDivisionParents :many
SELECT id, parent_id FROM divisions;

-- name: FindActAsTarget :one
-- BR4, BR5: the target of an act-as token when the actor may act as it, else no row. A system actor
-- may act as any active non-system account except itself. Another actor needs a Position of a lower
-- rank in a covered Division. The permission keys come from the database, never from the token (S05).
SELECT a.email, r.slug AS role_slug, r.permissions
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = sqlc.arg(target_id)
  AND a.status = 'ACTIVE'
  AND a.id <> sqlc.arg(actor_id)
  AND p.is_system = false
  AND (
      sqlc.arg(actor_is_system)::boolean
      OR (r.division_id = ANY(sqlc.arg(division_ids)::text[]) AND p.rank > sqlc.narg(actor_rank)::int)
  );

-- name: InsertActivity :exec
-- One activity log entry (platform/activity). The caller cuts the description to the 255 characters of the column.
INSERT INTO logging_activities (email, activity, description)
VALUES (sqlc.arg(email), sqlc.arg(activity)::"LogActivities", sqlc.arg(description));

-- name: ReadCompanyScope :many
-- ADR 0035 §4: the company ids on the access list of one account (platform/rbac). The caller decides
-- the all-companies case from the permission key and never reaches this query for it. An act-as
-- session passes the target account id.
SELECT company_id FROM account_companies WHERE account_id = $1 ORDER BY company_id;

-- name: InsertNotification :exec
-- BR25: one unread notification for each distinct account id (platform/notify). It runs in the caller's
-- transaction. The id and the slug are random; an unknown account fails on the foreign key.
INSERT INTO notifications (id, slug, account_id, title, message, link)
SELECT gen_random_uuid()::text, gen_random_uuid()::text, a.account_id, sqlc.arg(title)::text, sqlc.arg(message)::text, sqlc.narg(link)::text
FROM (SELECT DISTINCT unnest(sqlc.arg(account_ids)::text[]) AS account_id) AS a;

-- name: ReadSettingsRevision :one
-- ADR 0036 §4, D10: the one-row counter that every version write and every division tree change raises.
-- The reader reads it before each read. `writer` is the id of the transaction that last wrote the row,
-- so a revision number that a rolled-back transaction held never equals the number of a later commit.
SELECT revision, xmin::text AS writer FROM settings_revision WHERE id = 1;

-- name: ListSettingVersions :many
-- BR5, BR7: every live version of one key at every scope (platform/settings reader cache). A cancelled
-- version never applies, so it is not read (data.md). The reader picks the level and the date in memory.
SELECT id, scope_key, value, effective_from, effective_to
FROM settings_parameter_versions
WHERE parameter_key = sqlc.arg(parameter_key) AND cancelled_at IS NULL
ORDER BY effective_from, id;

-- name: ListSettingDivisions :many
-- BR6: the division tree that the reader cache holds: id, parent, and whether the division is deleted.
SELECT id, parent_id, (deleted_at IS NOT NULL)::boolean AS deleted FROM divisions;
