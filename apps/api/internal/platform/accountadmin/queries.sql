-- Queries of the shared account administration code (N3). The caller passes the DBTX, so every query runs in the
-- caller's transaction. Timestamps: `created_at` and `updated_at` hold the UTC wall clock (see the user module).

-- ── locks (the key numbers match lib/rbac/locks.ts and lib/account-session-lock.ts) ──

-- name: LockRbacGrant :exec
-- RBAC_GRANT: the lock that every Role writer takes.
SELECT pg_advisory_xact_lock(7301003::bigint);

-- name: LockAccountSessions :exec
-- D14: one lock per account for everything that creates or revokes its refresh tokens.
SELECT pg_advisory_xact_lock(7302001::int, hashtext(sqlc.arg(account_id)::text));

-- name: LockAccountRow :one
SELECT id FROM accounts WHERE id = sqlc.arg(id)::text FOR UPDATE;

-- ── account reads for the rules ───────────────────────────────────────────────

-- name: GetAccountAccess :one
-- The status and the protection facts of an account: its Role slug, whether its Position is a system one,
-- and the permission keys of its Role (the delegation rule, S2-F2).
SELECT a.id, a.status, r.slug AS role_slug, r.permissions, p.is_system AS position_is_system
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = sqlc.arg(id)::text;

-- name: ReadActorAccess :one
-- Spec §8: the actor's access comes from the database, never from the token claims.
SELECT a.status, r.permissions, p.is_system AS position_is_system
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = sqlc.arg(id)::text;

-- name: GetRoleForAssignment :one
SELECT r.id, r.slug, r.permissions, d.deleted_at AS division_deleted_at, p.is_system AS position_is_system
FROM roles r
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
WHERE r.id = sqlc.arg(id)::text;

-- ── writes ────────────────────────────────────────────────────────────────────

-- name: InsertAccount :one
-- The password period (BR37) starts when the account is created ACTIVE with the flag; a PENDING or SUSPENDED
-- account gets none (the CHECK of 00013 needs the flag and ACTIVE).
INSERT INTO accounts (id, email, password, status, role_id, must_change_password, default_password_since, created_at, updated_at)
VALUES (gen_random_uuid()::text, sqlc.arg(email), sqlc.arg(password), sqlc.arg(status)::"STATUS", sqlc.arg(role_id),
        sqlc.arg(must_change_password)::boolean,
        CASE WHEN sqlc.arg(status)::"STATUS" = 'ACTIVE' AND sqlc.arg(must_change_password)::boolean THEN now() END,
        (now() AT TIME ZONE 'UTC'), (now() AT TIME ZONE 'UTC'))
RETURNING id;

-- name: UpdateAccountStatus :execrows
-- The one status writer, so it keeps the period columns valid (the CHECKs of 00013, BR37 to BR39):
-- a marked account (locked for the default password) stays SUSPENDED when the new status is ACTIVE, and the mark
-- stays only while the account is SUSPENDED; the period runs only while the account is ACTIVE with the flag, and
-- an existing period is kept (it never restarts on a repeated ACTIVE).
UPDATE accounts SET
  status = CASE WHEN sqlc.arg(status)::"STATUS" = 'ACTIVE' AND locked_for_default_password_at IS NOT NULL THEN status ELSE sqlc.arg(status)::"STATUS" END,
  locked_for_default_password_at = CASE WHEN sqlc.arg(status)::"STATUS" = 'SUSPENDED' OR sqlc.arg(status)::"STATUS" = 'ACTIVE' THEN locked_for_default_password_at ELSE NULL END,
  default_password_since = CASE
    WHEN sqlc.arg(status)::"STATUS" = 'ACTIVE' AND must_change_password AND locked_for_default_password_at IS NULL
      THEN COALESCE(default_password_since, now())
    ELSE NULL END,
  updated_at = (now() AT TIME ZONE 'UTC')
WHERE id = sqlc.arg(id)::text;

-- name: ClearPasswordPeriod :execrows
-- The password change clears the period before it clears the flag (the CHECK needs the flag while a period runs).
UPDATE accounts SET default_password_since = NULL WHERE id = sqlc.arg(id)::text AND default_password_since IS NOT NULL;

-- name: LockAccountForDeadline :execrows
-- BR37 (D12): the account is locked only while it is still ACTIVE, still flagged, and its period is past the cutoff.
-- 0 rows means skip: a parallel password change, state change, or re-enable won.
UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now(), default_password_since = NULL,
       updated_at = (now() AT TIME ZONE 'UTC')
WHERE id = sqlc.arg(id)::text AND status = 'ACTIVE' AND must_change_password AND default_password_since <= sqlc.arg(cutoff)::timestamptz;

-- name: ReactivateLockedAccount :execrows
-- BR39 (D12): only an account locked by BR37 comes back; it keeps the flag and the password and starts a new period.
UPDATE accounts SET status = 'ACTIVE', locked_for_default_password_at = NULL, default_password_since = now(),
       updated_at = (now() AT TIME ZONE 'UTC')
WHERE id = sqlc.arg(id)::text AND status = 'SUSPENDED' AND locked_for_default_password_at IS NOT NULL;

-- name: SetPlaceholderAccountEmail :execrows
-- BR56 (D12): the email changes only while it is still the placeholder, so a parallel call or a real email gives 0 rows.
UPDATE accounts SET email = sqlc.arg(email)::text, updated_at = (now() AT TIME ZONE 'UTC')
WHERE id = sqlc.arg(id)::text AND email ~ '@no-email\.invalid$';

-- name: RevokeRefreshTokens :exec
UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE account_id = sqlc.arg(account_id)::text AND revoked_at IS NULL;

-- name: StampAccountRevocation :execrows
-- BR3: the revocation time comes from the Postgres clock, and the trigger keeps it from going down. Call it in the
-- transaction that holds the account lock, after the write of that transaction (L168).
UPDATE accounts SET sessions_revoked_at = GREATEST(sessions_revoked_at, clock_timestamp()) WHERE id = sqlc.arg(id)::text;

-- name: DeleteAccountInStatus :execrows
-- The status is checked again in the statement: a parallel status change must not purge an account in another
-- status (TOCTOU).
DELETE FROM accounts WHERE id = sqlc.arg(id)::text AND status::text = ANY(sqlc.arg(statuses)::text[]);

-- ── login identifiers (employee BR43, BR57, BR58) ──────────────────────────────────

-- name: InsertLoginIdentifier :exec
-- One EMAIL or EMPLOYEE_NUMBER row. The primary key is the guard: a taken value raises 23505.
INSERT INTO login_identifiers (identifier, kind, account_id)
VALUES (sqlc.arg(identifier)::text, sqlc.arg(kind)::login_identifier_kind, sqlc.arg(account_id)::text);

-- name: InsertUsernameIdentifier :execrows
-- 0 rows means that a concurrent writer took the name (the allocator reads again and picks the next number).
INSERT INTO login_identifiers (identifier, kind, account_id)
VALUES (sqlc.arg(identifier)::text, 'USERNAME', sqlc.arg(account_id)::text)
ON CONFLICT (identifier) DO NOTHING;

-- name: ListTakenIdentifiers :many
-- d11b-F2: every kind, because the primary key is shared. The prefix is [a-z0-9] only (UsernameBase guards it), so the
-- LIKE needs no escape. The text_pattern_ops index serves the prefix; the shape is an anchored regex of the same prefix.
SELECT identifier FROM login_identifiers
WHERE identifier LIKE sqlc.arg(prefix)::text || '%' AND identifier ~ sqlc.arg(shape)::text;

-- name: GetActiveUsername :one
-- The active username of an account (BR59). No row: the account has none (left out by the backfill, BR58 item 8).
SELECT identifier FROM login_identifiers
WHERE account_id = sqlc.arg(account_id)::text AND kind = 'USERNAME' AND retired_at IS NULL;

-- name: RetireUsernameIdentifier :execrows
-- BR59: the old row stays to reserve the name; it never logs in again.
UPDATE login_identifiers SET retired_at = now()
WHERE account_id = sqlc.arg(account_id)::text AND kind = 'USERNAME' AND retired_at IS NULL;

-- name: StampUsernameSelfChange :execrows
-- BR59 (D12): one conditional update is the limit. The change is free when the column is null or the interval is 0;
-- else the interval must have passed. 0 rows means too soon (or an unknown account).
UPDATE accounts SET username_changed_at = now(), updated_at = (now() AT TIME ZONE 'UTC')
WHERE id = sqlc.arg(id)::text
  AND (username_changed_at IS NULL
       OR sqlc.arg(interval_days)::int = 0
       OR username_changed_at + make_interval(days => sqlc.arg(interval_days)::int) <= now());

-- name: GetUsernameChangedAt :one
SELECT username_changed_at FROM accounts WHERE id = sqlc.arg(id)::text;

-- name: RevokeRefreshTokensExceptFamily :exec
-- A self change keeps the session that made it and ends every other one (BR59 item 4). A token whose family has
-- no live row fails the next call (ReadAuthState).
UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC')
WHERE account_id = sqlc.arg(account_id)::text AND revoked_at IS NULL AND family_id <> sqlc.arg(keep_family_id)::text;

-- name: ListCompanyCodes :many
-- Every company code, active or not: a username must not have the shape of a generated employee number (BR59 item 3).
SELECT code FROM companies;

-- name: ListAccountsForUsernameBackfill :many
-- BR58 item 8: the accounts with no active username, oldest first, with the name that the username comes from.
-- An account of an employee uses employees.full_name; an account without an employee uses the profile names.
SELECT a.id,
       COALESCE(e.full_name, btrim(COALESCE(u.first_name, '') || ' ' || COALESCE(u.last_name, '')))::text AS full_name
FROM accounts a
LEFT JOIN employees e ON e.account_id = a.id
LEFT JOIN users u ON u.account_id = a.id
WHERE NOT EXISTS (
  SELECT 1 FROM login_identifiers li WHERE li.account_id = a.id AND li.kind = 'USERNAME' AND li.retired_at IS NULL
)
ORDER BY a.created_at, a.id;

-- name: DeleteUsernameIdentifiers :exec
-- Down of 00014 only.
DELETE FROM login_identifiers WHERE kind = 'USERNAME';

-- ── company access list (ADR 0035, plan N3) ───────────────────────────────────

-- name: ListCompanyActiveByIds :many
-- One row per known id, with its active flag. An id with no row is unknown.
SELECT id, active FROM companies WHERE id = ANY(sqlc.arg(ids)::text[]);

-- name: InsertAccountCompanies :exec
-- Adds the ids to the company access list of one account. A link that exists stays once (the primary key
-- is the pair), so the statement never answers 23505.
INSERT INTO account_companies (account_id, company_id)
SELECT sqlc.arg(account_id)::text, c.company_id
FROM unnest(sqlc.arg(company_ids)::text[]) AS c(company_id)
ON CONFLICT (account_id, company_id) DO NOTHING;
