-- Queries of the `me` module: the self-service routes under /api/app/me. Every query takes the
-- token account (or its user row) and reads or writes only that account's rows (S05).
--
-- Columns of type `timestamp` hold the UTC wall clock, so a write uses (now() AT TIME ZONE 'UTC').

-- ---------------------------------------------------------------- profile

-- name: GetProfile :one
SELECT u.id AS user_id,
       a.id AS account_id, a.email, a.status, a.created_at,
       r.slug AS role_slug,
       d.name AS division_name, d.slug AS division_slug,
       p.name AS position_name, p.slug AS position_slug,
       u.first_name, u.last_name, u.photo, u.phone, u.whatsapp,
       a.must_change_password,
       a.username_changed_at,
       COALESCE((SELECT li.identifier FROM login_identifiers li
         WHERE li.account_id = a.id AND li.kind = 'USERNAME' AND li.retired_at IS NULL), '')::text AS username
FROM users u
JOIN accounts a ON a.id = u.account_id
JOIN roles r ON r.id = a.role_id
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
WHERE u.account_id = sqlc.arg(account_id);

-- name: UpdateProfile :execrows
-- A field changes only when its set_* flag is true: an absent field stays, and a null clears a nullable one.
UPDATE users
SET first_name = CASE WHEN sqlc.arg(set_first_name)::boolean THEN sqlc.arg(first_name)::text ELSE first_name END,
    last_name  = CASE WHEN sqlc.arg(set_last_name)::boolean  THEN sqlc.narg(last_name)::text ELSE last_name END,
    phone      = CASE WHEN sqlc.arg(set_phone)::boolean      THEN sqlc.narg(phone)::text ELSE phone END,
    whatsapp   = CASE WHEN sqlc.arg(set_whatsapp)::boolean   THEN sqlc.narg(whatsapp)::text ELSE whatsapp END,
    updated_at = (now() AT TIME ZONE 'UTC')
WHERE account_id = sqlc.arg(account_id);

-- name: GetUserPhoto :one
SELECT id, photo FROM users WHERE account_id = $1;

-- name: SetUserPhoto :execrows
UPDATE users
SET photo = sqlc.narg(photo)::text, updated_at = (now() AT TIME ZONE 'UTC')
WHERE id = sqlc.arg(id);

-- ---------------------------------------------------------------- password

-- name: LockAccountSessions :exec
-- The account session lock of ADR 0010 and D14 (namespace 7302001, the one of the TypeScript API). Take it
-- first in a transaction, before any row write: refresh, logout, and every revocation take the same lock.
SELECT pg_advisory_xact_lock(7302001, hashtext(sqlc.arg(account_id)::text));

-- name: GetAccountPassword :one
-- The hash and the flag "must change password" (employee BR23), read under the account session lock.
SELECT password, must_change_password FROM accounts WHERE id = $1;

-- name: SetAccountPassword :exec
-- A new password always clears the flag: the account chose it, so it is no longer the default (BR23).
UPDATE accounts
SET password = sqlc.arg(password), must_change_password = false, updated_at = (now() AT TIME ZONE 'UTC')
WHERE id = sqlc.arg(id);

-- The end of every session, the revocation time, and the new session of a password change are in
-- platform/devicesession (shared with the admin revoke sites).

-- ---------------------------------------------------------------- device sessions
-- A session is live when it has not ended, its absolute end is in the future, and its family has a live refresh row
-- (data.md → Data rules). Every query takes the token account (S05): another account's id never matches.

-- name: ListLiveSessions :many
SELECT s.id, s.family_id, s.device_label, s.ip, s.last_ip, s.started_at, s.last_seen_at, s.absolute_expires_at, s.reauth_at
FROM auth_sessions s
WHERE s.account_id = sqlc.arg(account_id)
  AND s.ended_at IS NULL
  AND s.absolute_expires_at > sqlc.arg(now)::timestamptz
  AND EXISTS (
      SELECT 1 FROM refresh_tokens r
      WHERE r.family_id = s.family_id AND r.account_id = s.account_id AND r.revoked_at IS NULL
        AND r.expires_at > (sqlc.arg(now)::timestamptz AT TIME ZONE 'UTC'))
ORDER BY s.last_seen_at DESC, s.id;

-- name: GetCallerSessionReauth :one
-- The session of the caller, read again under the account lock (D14): it must be live now. A session that ended after the
-- request passed the guard (a password change, an end from another device) has no row, so the caller answers 401. The row
-- gives the step-up time, so the window is checked under the lock as well (SP-BR9, SP-BR13).
SELECT s.reauth_at
FROM auth_sessions s
WHERE s.family_id = sqlc.arg(family_id)
  AND s.account_id = sqlc.arg(account_id)
  AND s.ended_at IS NULL
  AND s.absolute_expires_at > sqlc.arg(now)::timestamptz
  AND EXISTS (
      SELECT 1 FROM refresh_tokens r
      WHERE r.family_id = s.family_id AND r.account_id = s.account_id AND r.revoked_at IS NULL
        AND r.expires_at > (sqlc.arg(now)::timestamptz AT TIME ZONE 'UTC'));

-- name: GetOtherLiveSession :one
-- One live session of the account that is not the current one. No row answers 404 for an unknown id, an ended session,
-- another account's session, and the current session alike, so the id is no oracle (SP-BR8).
SELECT s.id, s.family_id, s.device_label
FROM auth_sessions s
WHERE s.id = sqlc.arg(id)
  AND s.account_id = sqlc.arg(account_id)
  AND s.family_id <> sqlc.arg(current_family)::text
  AND s.ended_at IS NULL
  AND s.absolute_expires_at > sqlc.arg(now)::timestamptz
  AND EXISTS (
      SELECT 1 FROM refresh_tokens r
      WHERE r.family_id = s.family_id AND r.account_id = s.account_id AND r.revoked_at IS NULL
        AND r.expires_at > (sqlc.arg(now)::timestamptz AT TIME ZONE 'UTC'));

-- name: EndSessionRow :execrows
UPDATE auth_sessions
SET ended_at = sqlc.arg(ended_at)::timestamptz, end_reason = 'REMOTE'
WHERE id = sqlc.arg(id) AND account_id = sqlc.arg(account_id) AND ended_at IS NULL;

-- name: EndOtherLiveSessions :many
-- SP-BR9: every other live session of the account. It returns the families, so the caller revokes their refresh rows in
-- the same transaction.
UPDATE auth_sessions s
SET ended_at = sqlc.arg(ended_at)::timestamptz, end_reason = 'REMOTE'
WHERE s.account_id = sqlc.arg(account_id)
  AND s.family_id <> sqlc.arg(current_family)::text
  AND s.ended_at IS NULL
  AND s.absolute_expires_at > sqlc.arg(ended_at)::timestamptz
  AND EXISTS (
      SELECT 1 FROM refresh_tokens r
      WHERE r.family_id = s.family_id AND r.account_id = s.account_id AND r.revoked_at IS NULL
        AND r.expires_at > (sqlc.arg(ended_at)::timestamptz AT TIME ZONE 'UTC'))
RETURNING s.family_id;

-- name: RevokeFamiliesOfAccount :exec
UPDATE refresh_tokens
SET revoked_at = sqlc.arg(revoked_at)::timestamp
WHERE account_id = sqlc.arg(account_id) AND family_id = ANY(sqlc.arg(family_ids)::text[]) AND revoked_at IS NULL;

-- name: SetSessionReauth :execrows
-- SP-BR13: the time only grows. A session that ended, or that passed its absolute end, answers 0 rows. The predicate
-- sits in the UPDATE, so a revoke that commits after the password check cannot be followed by a step-up (D14). A session
-- with no live refresh row (idle end not marked yet) answers 0 rows too (retro s7-F2).
UPDATE auth_sessions s
SET reauth_at = GREATEST(s.reauth_at, sqlc.arg(reauth_at)::timestamptz)
WHERE s.family_id = sqlc.arg(family_id) AND s.account_id = sqlc.arg(account_id) AND s.ended_at IS NULL
  AND s.absolute_expires_at > sqlc.arg(reauth_at)::timestamptz
  AND EXISTS (
      SELECT 1 FROM refresh_tokens r
      WHERE r.family_id = s.family_id AND r.account_id = s.account_id AND r.revoked_at IS NULL
        AND r.expires_at > (sqlc.arg(reauth_at)::timestamptz AT TIME ZONE 'UTC'));

-- ---------------------------------------------------------------- address

-- name: GetUserIDByAccount :one
SELECT id FROM users WHERE account_id = $1;

-- name: LockUser :one
-- Serializes the writes of one user's addresses, so two parallel "make default" calls leave one default.
SELECT id FROM users WHERE id = $1 FOR UPDATE;

-- name: ListAddresses :many
SELECT id, label, street, city, province, postal_code, is_default, created_at, updated_at
FROM addresses
WHERE user_id = $1
ORDER BY created_at ASC, id ASC;

-- name: CreateAddress :one
INSERT INTO addresses (id, user_id, label, street, city, province, postal_code, is_default, updated_at)
VALUES (gen_random_uuid()::text, sqlc.arg(user_id), sqlc.arg(label), sqlc.arg(street), sqlc.arg(city), sqlc.arg(province),
        sqlc.narg(postal_code), sqlc.arg(is_default), (now() AT TIME ZONE 'UTC'))
RETURNING id, label, street, city, province, postal_code, is_default, created_at, updated_at;

-- name: AddressExists :one
SELECT EXISTS (SELECT 1 FROM addresses WHERE id = $1 AND user_id = $2)::boolean AS found;

-- name: ClearDefaultAddresses :exec
UPDATE addresses SET is_default = false WHERE user_id = $1 AND is_default;

-- name: UpdateAddress :one
-- A field changes only when its set_* flag is true (null clears postal_code).
UPDATE addresses
SET label       = CASE WHEN sqlc.arg(set_label)::boolean       THEN sqlc.arg(label)::text ELSE label END,
    street      = CASE WHEN sqlc.arg(set_street)::boolean      THEN sqlc.arg(street)::text ELSE street END,
    city        = CASE WHEN sqlc.arg(set_city)::boolean        THEN sqlc.arg(city)::text ELSE city END,
    province    = CASE WHEN sqlc.arg(set_province)::boolean    THEN sqlc.arg(province)::text ELSE province END,
    postal_code = CASE WHEN sqlc.arg(set_postal_code)::boolean THEN sqlc.narg(postal_code)::text ELSE postal_code END,
    is_default  = CASE WHEN sqlc.arg(set_is_default)::boolean  THEN sqlc.arg(is_default)::boolean ELSE is_default END,
    updated_at  = (now() AT TIME ZONE 'UTC')
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)
RETURNING id, label, street, city, province, postal_code, is_default, created_at, updated_at;

-- name: DeleteAddress :execrows
DELETE FROM addresses WHERE id = $1 AND user_id = $2;

-- name: SetAddressDefault :one
UPDATE addresses
SET is_default = true, updated_at = (now() AT TIME ZONE 'UTC')
WHERE id = $1 AND user_id = $2
RETURNING id, label, street, city, province, postal_code, is_default, created_at, updated_at;

-- ---------------------------------------------------------------- signature

-- name: GetActiveSignature :one
SELECT id, file_key, created_at
FROM user_signatures
WHERE user_id = $1 AND deactivated_at IS NULL;

-- name: DeactivateSignatures :execrows
-- Keeps the row and its object: only the active mark ends.
UPDATE user_signatures
SET deactivated_at = (now() AT TIME ZONE 'UTC')
WHERE user_id = $1 AND deactivated_at IS NULL;

-- name: InsertSignature :one
-- The partial unique index user_signatures_one_active_per_user refuses a second active row (23505).
INSERT INTO user_signatures (id, user_id, file_key)
VALUES (gen_random_uuid()::text, $1, $2)
RETURNING id, file_key, created_at;

-- ---------------------------------------------------------------- notification

-- name: ListNotifications :many
SELECT slug, type, title, message, link, read_at, created_at
FROM notifications
WHERE account_id = sqlc.arg(account_id)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(take)::int OFFSET sqlc.arg(skip)::int;

-- name: CountNotifications :one
SELECT count(*)::int FROM notifications WHERE account_id = $1;

-- name: CountUnreadNotifications :one
SELECT count(*)::int FROM notifications WHERE account_id = $1 AND read_at IS NULL;

-- name: MarkNotificationRead :execrows
-- The read_at IS NULL guard is the atomic check: a repeat changes nothing and keeps the first read_at.
UPDATE notifications
SET read_at = (now() AT TIME ZONE 'UTC')
WHERE account_id = $1 AND slug = $2 AND read_at IS NULL;

-- name: GetNotification :one
SELECT slug, type, title, message, link, read_at, created_at
FROM notifications
WHERE account_id = $1 AND slug = $2;

-- ---------------------------------------------------------------- act-as

-- name: GetActAsTarget :one
SELECT a.id, a.email, u.first_name, u.last_name, r.slug AS role_slug
FROM accounts a
JOIN roles r ON r.id = a.role_id
LEFT JOIN users u ON u.account_id = a.id
WHERE a.id = $1;

-- name: GetAccountEmail :one
SELECT email FROM accounts WHERE id = $1;

-- name: ListAccountCompanyIds :many
-- The companies on the access list of one account: the tags of an act-as start or end entry (BR-L1, BR-L8). An
-- account with an empty list gives no row, so the entry stays untagged.
SELECT company_id FROM account_companies WHERE account_id = $1 ORDER BY company_id;

-- name: ListActAsTargets :many
-- BR4, BR5, BR13: the accounts the actor may act as, in one paged query (D09). The condition is the one
-- of FindActAsTarget in platform/db. A non-system actor with no rank or no covered Division gets no call.
SELECT a.id, a.email, u.first_name, u.last_name, d.name AS division_name, p.name AS position_name
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
LEFT JOIN users u ON u.account_id = a.id
WHERE a.status = 'ACTIVE'
  AND a.id <> sqlc.arg(actor_id)
  AND p.is_system = false
  AND (sqlc.arg(actor_is_system)::boolean
       OR (r.division_id = ANY(sqlc.arg(division_ids)::text[]) AND p.rank > sqlc.narg(actor_rank)::int))
  AND (sqlc.arg(scope_all)::boolean
       OR (EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id)
           AND NOT EXISTS (SELECT 1 FROM account_companies ac
                           WHERE ac.account_id = a.id AND ac.company_id <> ALL(sqlc.arg(company_ids)::text[]))
           AND NOT (r.permissions @> ARRAY['company:access:all']::text[])))
  AND (sqlc.narg(search)::text IS NULL
       OR u.first_name ILIKE '%' || sqlc.narg(search)::text || '%' ESCAPE '\'
       OR u.last_name ILIKE '%' || sqlc.narg(search)::text || '%' ESCAPE '\'
       OR a.email ILIKE '%' || sqlc.narg(search)::text || '%' ESCAPE '\')
ORDER BY u.first_name ASC, a.email ASC
LIMIT sqlc.arg(take)::int OFFSET sqlc.arg(skip)::int;

-- name: CountActAsTargets :one
SELECT count(*)::int
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
LEFT JOIN users u ON u.account_id = a.id
WHERE a.status = 'ACTIVE'
  AND a.id <> sqlc.arg(actor_id)
  AND p.is_system = false
  AND (sqlc.arg(actor_is_system)::boolean
       OR (r.division_id = ANY(sqlc.arg(division_ids)::text[]) AND p.rank > sqlc.narg(actor_rank)::int))
  AND (sqlc.arg(scope_all)::boolean
       OR (EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id)
           AND NOT EXISTS (SELECT 1 FROM account_companies ac
                           WHERE ac.account_id = a.id AND ac.company_id <> ALL(sqlc.arg(company_ids)::text[]))
           AND NOT (r.permissions @> ARRAY['company:access:all']::text[])))
  AND (sqlc.narg(search)::text IS NULL
       OR u.first_name ILIKE '%' || sqlc.narg(search)::text || '%' ESCAPE '\'
       OR u.last_name ILIKE '%' || sqlc.narg(search)::text || '%' ESCAPE '\'
       OR a.email ILIKE '%' || sqlc.narg(search)::text || '%' ESCAPE '\');

-- ---------------------------------------------------------------- Web Push subscriptions

-- name: LockPushDevices :exec
-- BR39, D14: the device cap is a count, so two registrations of one account take turns. Namespace 7302002 is
-- new (7302001 is the account session lock); it never meets another key. Take it first in the transaction.
SELECT pg_advisory_xact_lock(7302002, hashtext(sqlc.arg(account_id)::text));

-- name: CountPushSubscriptionsExcept :one
-- BR39: the devices of the account other than the endpoint that is being registered.
SELECT count(*)::bigint FROM push_subscriptions
WHERE account_id = sqlc.arg(account_id) AND endpoint_hash <> sqlc.arg(endpoint_hash);

-- name: UpsertPushSubscription :one
-- BR36, BR38: one row for each endpoint. A conflict on endpoint_hash moves the row to the caller and replaces
-- the keys (S11 by natural key). `previous_account_id` is the owner before the statement: empty for a new
-- endpoint, so the service writes the activity row only when the owner is new. The result has no endpoint and no key.
WITH previous AS (
    SELECT account_id FROM push_subscriptions WHERE endpoint_hash = sqlc.arg(endpoint_hash)
)
INSERT INTO push_subscriptions (account_id, endpoint, endpoint_hash, p256dh, auth, vapid_key_id, updated_at)
VALUES (sqlc.arg(account_id), sqlc.arg(endpoint), sqlc.arg(endpoint_hash), sqlc.arg(p256dh), sqlc.arg(auth), sqlc.arg(vapid_key_id), now())
ON CONFLICT (endpoint_hash) DO UPDATE SET
    account_id = EXCLUDED.account_id,
    p256dh = EXCLUDED.p256dh,
    auth = EXCLUDED.auth,
    vapid_key_id = EXCLUDED.vapid_key_id,
    updated_at = now()
RETURNING endpoint_hash, created_at, COALESCE((SELECT p.account_id FROM previous p), '')::text AS previous_account_id;

-- name: GetPushSubscriptionByHash :one
-- S05, BR48: an own row only. The columns are the summary; the endpoint and the keys never leave the table.
SELECT endpoint_hash, created_at FROM push_subscriptions
WHERE endpoint_hash = sqlc.arg(endpoint_hash) AND account_id = sqlc.arg(account_id);

-- name: DeletePushSubscriptionByHash :execrows
-- BR45: the same predicate as the status. Zero rows is a 404 (unknown hash or another account's row).
DELETE FROM push_subscriptions WHERE endpoint_hash = sqlc.arg(endpoint_hash) AND account_id = sqlc.arg(account_id);

-- name: ListPushTargets :many
-- BR34: one row for each subscription of the account of each notification, in one statement (no N+1). The
-- fan-out job turns each row into one send job. The join on account_id is the owner rule of BR38.
SELECT n.id AS notification_id, s.id AS subscription_id
FROM notifications n
JOIN push_subscriptions s ON s.account_id = n.account_id
WHERE n.id = ANY(sqlc.arg(notification_ids)::text[])
ORDER BY n.id, s.id
LIMIT sqlc.arg(max_rows)::bigint;

-- name: GetPushSendRow :one
-- BR38, AC74: the send job reads the notification and the subscription in one statement and joins them on
-- the owner. No row means the subscription moved to another account or is gone. age_micros is the age of the
-- notification by the clock of the database, so the deadline does not depend on the clock of the worker.
-- db_now is the instant of that age. Both values are exact: whole microseconds, no float. Quiet hours take the
-- absolute deadline (db_now - age + TTL) from them, so a slow connection or a slow answer cannot move it (AC79).
SELECT n.title, n.message, n.link,
       s.endpoint, s.p256dh, s.auth, s.vapid_key_id,
       ROUND(EXTRACT(EPOCH FROM (localtimestamp - n.created_at)) * 1000000)::bigint AS age_micros,
       now()::timestamptz AS db_now
FROM notifications n
JOIN push_subscriptions s ON s.account_id = n.account_id
WHERE n.id = sqlc.arg(notification_id) AND s.id = sqlc.arg(subscription_id);

-- name: DeletePushSubscriptionByID :execrows
-- BR41: the push service said the endpoint is gone (404, 410), or the address check refused its host.
DELETE FROM push_subscriptions WHERE id = sqlc.arg(id);

-- name: DeleteStalePushSubscription :execrows
-- AC65: delete a row whose key is not the configured one. The key id is part of the predicate, so a row that
-- the browser registered again with the new key between the read and this delete stays.
DELETE FROM push_subscriptions WHERE id = sqlc.arg(id) AND vapid_key_id = sqlc.arg(vapid_key_id);

-- name: GetOwnEmployeeID :one
-- BR22, AB10: the employee of the token account. No row means the account has no employee. The route has no
-- employee id parameter, so this is the only way to name an employee.
SELECT id FROM employees WHERE account_id = sqlc.arg(account_id)::text;

-- name: ListRosterStatuses :many
-- BR22: the state of the rosters that gave the entries of the days (APPROVED or LOCKED).
SELECT id, status::text AS status FROM schedule_rosters WHERE id = ANY(sqlc.arg(ids)::text[]);
