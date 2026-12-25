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
       ))::boolean AS family_live,
       a.must_change_password
FROM accounts a
WHERE a.id = sqlc.arg(account_id);

-- name: ReadSessionReauth :one
-- SP-BR13: the step-up time of the device session of the token. No row (a family with no session row, an ended
-- session, or a session of another account) answers no rows, and the guard fails closed. The browser sends no proof.
SELECT reauth_at
FROM auth_sessions
WHERE family_id = sqlc.arg(family_id) AND account_id = sqlc.arg(account_id) AND ended_at IS NULL
  AND absolute_expires_at > sqlc.arg(now)::timestamptz;

-- name: GetAccountStatus :one
-- requireActive for a user who is not the token account (act-as: the target).
SELECT status, must_change_password FROM accounts WHERE id = $1;

-- name: ReadActAsActor :one
-- The actor of an act-as start: its status, Position (ADR 0007), and whether it holds the all-companies
-- scope (a system Position or the key company:access:all; ADR 0035 §3).
SELECT a.status, p.is_system, p.rank,
       COALESCE(p.is_system OR r.permissions @> ARRAY['company:access:all']::text[], false)::bool AS company_all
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
-- Company scope (user BR5, act-as BR10): an actor without the all-companies scope needs a target whose
-- company list is not empty, lies inside the actor list, and holds no all-companies key.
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
  )
  AND (
      sqlc.arg(scope_all)::boolean
      OR (
          EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id)
          AND NOT EXISTS (
              SELECT 1 FROM account_companies ac
              WHERE ac.account_id = a.id AND ac.company_id <> ALL(sqlc.arg(company_ids)::text[])
          )
          AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
      )
  );

-- name: TargetInCompanyScope :one
-- The company part of FindActAsTarget alone, so a caller can tell a company refusal (404) from a rank or
-- Division refusal (403). No row means that the account does not exist.
SELECT (
    sqlc.arg(scope_all)::boolean
    OR (
        EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id)
        AND NOT EXISTS (
            SELECT 1 FROM account_companies ac
            WHERE ac.account_id = a.id AND ac.company_id <> ALL(sqlc.arg(company_ids)::text[])
        )
        AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
    )
)::bool AS in_scope
FROM accounts a
JOIN roles r ON r.id = a.role_id
WHERE a.id = sqlc.arg(target_id)::text;

-- name: InsertActivity :exec
-- One activity log entry (platform/activity). The caller cuts the description to the 255 characters of the column.
INSERT INTO logging_activities (email, activity, description)
VALUES (sqlc.arg(email), sqlc.arg(activity)::"LogActivities", sqlc.arg(description));

-- name: InsertActivityCompanies :exec
-- One activity log entry per company, in one statement (activity-log BR-L1, plan N4). The caller passes
-- distinct, non-empty company ids and cuts the description to the 255 characters of the column.
INSERT INTO logging_activities (email, activity, description, company_id)
SELECT sqlc.arg(email), sqlc.arg(activity)::"LogActivities", sqlc.arg(description), c.company_id
FROM unnest(sqlc.arg(company_ids)::text[]) AS c(company_id);

-- name: ReadCompanyScope :many
-- ADR 0035 §4: the company ids on the access list of one account (platform/rbac). The caller decides
-- the all-companies case from the permission key and never reaches this query for it. An act-as
-- session passes the target account id.
SELECT company_id FROM account_companies WHERE account_id = $1 ORDER BY company_id;

-- name: InsertNotification :many
-- BR25: one unread notification for each distinct account id (platform/notify). It runs in the caller's
-- transaction. The id and the slug are random; an unknown account fails on the foreign key. The ids
-- go to the push fan-out job (BR34).
INSERT INTO notifications (id, slug, account_id, title, message, link)
SELECT gen_random_uuid()::text, gen_random_uuid()::text, a.account_id, sqlc.arg(title)::text, sqlc.arg(message)::text, sqlc.narg(link)::text
FROM (SELECT DISTINCT unnest(sqlc.arg(account_ids)::text[]) AS account_id) AS a
RETURNING id, account_id;

-- name: InsertNotifications :exec
-- The batch form of InsertNotification (D09): one statement writes many notices, each with its own message. The arrays hold
-- one element per row. An empty link is stored as no link. The caller removes the repeated (account, message) rows.
INSERT INTO notifications (id, slug, account_id, title, message, link)
SELECT gen_random_uuid()::text, gen_random_uuid()::text, t.account_id, t.title, t.message, NULLIF(t.link, '')
FROM (
    SELECT unnest(sqlc.arg(account_ids)::text[]) AS account_id, unnest(sqlc.arg(titles)::text[]) AS title,
           unnest(sqlc.arg(messages)::text[]) AS message, unnest(sqlc.arg(links)::text[]) AS link
) AS t;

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

-- name: LockCatalogSync :exec
-- BR2, ADR 0036 §2: one catalog sync runs at a time. Two migrate runs that start together take turns,
-- so neither seeds a first version twice. The lock ends with the transaction.
SELECT pg_advisory_xact_lock(hashtext('settings_catalog_sync'));

-- name: ListCatalogParameters :many
-- ADR 0036 §2: the stored catalog entries, for the sync to compare with the registry.
SELECT key, owner_module, name, description, value_type, unit, value_schema, limits, sensitive, scope_levels::text[] AS scope_levels
FROM settings_parameters
ORDER BY key;

-- name: UpsertCatalogParameter :exec
-- BR2: the only writer of settings_parameters. `limits` is the empty object when the entry has none.
INSERT INTO settings_parameters (key, owner_module, name, description, value_type, unit, value_schema, limits, sensitive, scope_levels, updated_at)
VALUES (sqlc.arg(key), sqlc.arg(owner_module), sqlc.arg(name), sqlc.narg(description), sqlc.arg(value_type), sqlc.narg(unit),
        sqlc.arg(value_schema)::jsonb, sqlc.arg(limits)::jsonb, sqlc.arg(sensitive), sqlc.arg(scope_levels)::text[]::settings_scope_level[], now())
ON CONFLICT (key) DO UPDATE SET
    owner_module = EXCLUDED.owner_module,
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    value_type = EXCLUDED.value_type,
    unit = EXCLUDED.unit,
    value_schema = EXCLUDED.value_schema,
    limits = EXCLUDED.limits,
    sensitive = EXCLUDED.sensitive,
    scope_levels = EXCLUDED.scope_levels,
    updated_at = now();

-- name: CountCatalogRowsHeld :one
-- BR2: how many version rows and change rows hold one catalog key. The sync drops a key only when the
-- answer is 0. `settings_changes` has no foreign key to the key (data.md), so it is counted here.
SELECT (
    CASE sqlc.arg(target_type)::settings_target_type
        WHEN 'parameter' THEN (SELECT count(*) FROM settings_parameter_versions WHERE parameter_key = sqlc.arg(target_key)::text)
        WHEN 'workflow' THEN (SELECT count(*) FROM workflow_versions WHERE process_key = sqlc.arg(target_key)::text)
        ELSE (SELECT count(*) FROM template_versions WHERE template_key = sqlc.arg(target_key)::text)
    END
    + (SELECT count(*) FROM settings_changes WHERE target_type = sqlc.arg(target_type)::settings_target_type AND target_key = sqlc.arg(target_key)::text)
)::bigint AS rows_held;

-- name: DeleteCatalogParameter :exec
DELETE FROM settings_parameters WHERE key = $1;

-- name: ListCatalogProcesses :many
-- `has_version` is true when the process has any workflow version, cancelled or not: the seed runs once.
SELECT p.key, p.name, p.approver_permissions, p.conditions, p.allows_atasan,
       EXISTS (SELECT 1 FROM workflow_versions v WHERE v.process_key = p.key) AS has_version
FROM workflow_processes p
ORDER BY p.key;

-- name: UpsertCatalogProcess :exec
INSERT INTO workflow_processes (key, name, approver_permissions, conditions, allows_atasan, updated_at)
VALUES (sqlc.arg(key), sqlc.arg(name), sqlc.arg(approver_permissions)::text[], sqlc.arg(conditions)::text[], sqlc.arg(allows_atasan)::boolean, now())
ON CONFLICT (key) DO UPDATE SET
    name = EXCLUDED.name,
    approver_permissions = EXCLUDED.approver_permissions,
    conditions = EXCLUDED.conditions,
    allows_atasan = EXCLUDED.allows_atasan,
    updated_at = now();

-- name: DeleteCatalogProcess :exec
DELETE FROM workflow_processes WHERE key = $1;

-- name: InsertSeedWorkflowVersion :one
-- N4: the first workflow version of a process, for all companies (`company_id` null), from the sync date.
INSERT INTO workflow_versions (process_key, effective_from, updated_at)
VALUES (sqlc.arg(process_key), sqlc.arg(effective_from), now())
RETURNING id;

-- name: InsertSeedWorkflowStep :exec
INSERT INTO workflow_steps (version_id, step_order, approver_permission, escalation_permission, time_limit_hours)
VALUES (sqlc.arg(version_id), sqlc.arg(step_order), sqlc.arg(approver_permission), sqlc.arg(escalation_permission), sqlc.arg(time_limit_hours));

-- name: ListCatalogTemplates :many
-- `has_version` is true when the template has any version, cancelled or not: the seed runs once.
SELECT t.key, t.name, t.kind, t.allowed_placeholders,
       EXISTS (SELECT 1 FROM template_versions v WHERE v.template_key = t.key) AS has_version
FROM templates t
ORDER BY t.key;

-- name: UpsertCatalogTemplate :exec
INSERT INTO templates (key, name, kind, allowed_placeholders, updated_at)
VALUES (sqlc.arg(key), sqlc.arg(name), sqlc.arg(kind), sqlc.arg(allowed_placeholders)::text[], now())
ON CONFLICT (key) DO UPDATE SET
    name = EXCLUDED.name,
    kind = EXCLUDED.kind,
    allowed_placeholders = EXCLUDED.allowed_placeholders,
    updated_at = now();

-- name: DeleteCatalogTemplate :exec
DELETE FROM templates WHERE key = $1;

-- name: InsertSeedTemplateVersion :exec
INSERT INTO template_versions (template_key, title, body, effective_from, updated_at)
VALUES (sqlc.arg(template_key), sqlc.arg(title), sqlc.arg(body), sqlc.arg(effective_from), now());

-- Approval steps (ADR 0038, platform/approval) -----------------------------------------------------

-- name: ResolveApprovalWorkflowVersion :one
-- The version of the company that is effective on the date, else the all-companies version (Settings BR22).
SELECT id, company_id
FROM workflow_versions
WHERE process_key = @process_key AND cancelled_at IS NULL
  AND effective_from <= @on_date::date AND (effective_to IS NULL OR effective_to > @on_date::date)
  AND (company_id IS NULL OR company_id = sqlc.narg(company_id)::text)
ORDER BY (company_id IS NULL) ASC
LIMIT 1;

-- name: ListApprovalWorkflowSteps :many
SELECT step_order, approver_kind, approver_permission, escalation_permission, time_limit_hours
FROM workflow_steps
WHERE version_id = @version_id
ORDER BY step_order ASC;

-- name: ListApprovalKeyHolders :many
-- The active accounts that hold the key (a system position holds every key) and have every company of
-- the set in scope. `company:access:all` and a system position cover every company. An empty set is a
-- scope not bound to one company: only `company:access:all` or a system position qualify.
SELECT a.id
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.status = 'ACTIVE'
  AND (sqlc.narg(exclude_id)::text IS NULL OR a.id <> sqlc.narg(exclude_id)::text)
  AND (p.is_system OR sqlc.arg(permission)::text = ANY(r.permissions))
  AND (p.is_system OR sqlc.arg(all_key)::text = ANY(r.permissions)
       OR (cardinality(sqlc.arg(company_ids)::text[]) > 0
           AND NOT EXISTS (SELECT 1 FROM unnest(sqlc.arg(company_ids)::text[]) AS c(id)
                           WHERE NOT EXISTS (SELECT 1 FROM account_companies ac
                                             WHERE ac.account_id = a.id AND ac.company_id = c.id))))
ORDER BY a.id ASC;

-- name: ListApprovalKeyHoldersByPair :many
-- The batch form of ListApprovalKeyHolders for one company in each pair (D09). The arrays have one entry for each pair and the
-- same length. A row is one holder of one pair, with the same rules as the single form: an active account that holds the key
-- (a system position holds every key) and has the company in scope (`company:access:all` and a system position cover every company).
SELECT t.permission::text AS permission, t.company_id::text AS company_id, a.id AS account_id
FROM (
    SELECT unnest(sqlc.arg(permissions)::text[]) AS permission, unnest(sqlc.arg(company_ids)::text[]) AS company_id
) AS t
JOIN accounts a ON a.status = 'ACTIVE'
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE (p.is_system OR t.permission = ANY(r.permissions))
  AND (p.is_system OR sqlc.arg(all_key)::text = ANY(r.permissions)
       OR EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = t.company_id))
ORDER BY t.permission ASC, t.company_id ASC, a.id ASC;

-- Calendar reader (ADR 0038, docs/modules/calendar BR12 to BR14, BR24) --------------------------------------

-- name: ResolveCalendarDays :many
-- One row per date of [from_date, to_date]. The calendar of a date is the assignment of the location whose period
-- holds the date, else the default calendar of the company of the location (BR12). The query returns both ids and
-- the caller picks the assignment first: both are null when neither exists. An unknown location returns no row.
-- The entry is the LIVE entry of the chosen calendar and date whose scope is `*` or the employee type; a specific
-- scope wins over `*`. Empty `employee_type_id` matches `*` only. The entry columns are null when no entry
-- matches: a normal work day (BR13). It reads only the database (BR24).
WITH loc AS (
    SELECT id, company_id FROM locations WHERE id = @location_id::text
),
days AS (
    SELECT g.d::date AS day FROM generate_series(@from_date::date, @to_date::date, interval '1 day') AS g(d)
),
matched AS (
    SELECT DISTINCT ON (e.calendar_id, e.entry_date)
           e.calendar_id, e.entry_date, e.id, e.effect, e.work_from, e.work_until, e.name, e.day_type_id
    FROM calendar_entries e
    JOIN calendar_entry_scopes s ON s.entry_id = e.id AND s.live
    WHERE e.status = 'LIVE'
      AND e.entry_date BETWEEN @from_date::date AND @to_date::date
      AND s.scope_key IN ('*', @employee_type_id::text)
    ORDER BY e.calendar_id, e.entry_date, (s.scope_key = '*') ASC, e.id ASC
)
SELECT days.day::date AS day,
       a.calendar_id AS assigned_calendar_id, dc.id AS default_calendar_id,
       m.id AS entry_id, m.effect AS effect, m.work_from, m.work_until, m.name AS entry_name,
       m.day_type_id, i.code AS day_type_code, i.name AS day_type_name
FROM days
CROSS JOIN loc
LEFT JOIN calendar_location_assignments a ON a.location_id = loc.id AND a.period @> days.day
LEFT JOIN calendars dc ON dc.company_id = loc.company_id AND dc.is_default
LEFT JOIN matched m ON m.calendar_id = COALESCE(a.calendar_id, dc.id) AND m.entry_date = days.day
LEFT JOIN reference_list_items i ON i.id = m.day_type_id
ORDER BY days.day ASC;

-- Privacy notice reader (docs/modules/privacy-notice BR9 to BR11, BR15) -------------------------------------

-- name: GetPrivacyNoticeStatusRow :one
-- One statement, so the three facts come from one snapshot. `req` is the required version of BR9: the latest
-- published material version (a tie goes to the higher number) that is already published on the business date by
-- the local date of `zone`, and whose audience holds the company and, when it lists employee types, the type. The
-- row is absent when nothing is required. `acknowledged` is BR10: an acknowledgement of any version published at or
-- after the required one. `has_any_ack` is the grace condition of BR11: the employee has some acknowledgement.
-- It reads stored rows only.
WITH req AS (
    SELECT v.id, v.version_no, v.published_at,
           (v.published_at AT TIME ZONE @zone::text)::date AS published_on
    FROM privacy_notice_versions v
    WHERE v.status = 'PUBLISHED'
      AND v.material IS TRUE
      AND (v.published_at AT TIME ZONE @zone::text)::date <= @business_date::date
      AND EXISTS (
          SELECT 1 FROM privacy_notice_version_companies c
          WHERE c.version_id = v.id AND c.company_id = @company_id::text)
      AND (NOT EXISTS (SELECT 1 FROM privacy_notice_version_employee_types t WHERE t.version_id = v.id)
           OR EXISTS (
               SELECT 1 FROM privacy_notice_version_employee_types t
               WHERE t.version_id = v.id AND t.employee_type_id = @employee_type_id::text))
    ORDER BY v.published_at DESC, v.version_no DESC
    LIMIT 1
)
SELECT req.id AS version_id, req.published_on,
       EXISTS (
           SELECT 1 FROM privacy_notice_acknowledgements a
           JOIN privacy_notice_versions av ON av.id = a.version_id
           WHERE a.employee_id = @employee_id::text
             AND (av.published_at, av.version_no) >= (req.published_at, req.version_no)
       ) AS acknowledged,
       EXISTS (
           SELECT 1 FROM privacy_notice_acknowledgements a WHERE a.employee_id = @employee_id::text
       ) AS has_any_ack
FROM req;

-- name: TakePrivacyNoticePublishLockShared :exec
-- BR13: the acknowledgement takes the publish lock shared (namespace 7_308_005 of the registry; second key 0) before it
-- reads the current version. A publication holds it exclusive until it commits, so an acknowledgement never inserts
-- a row for a version that a publication in flight has just replaced.
SELECT pg_advisory_xact_lock_shared(@namespace::int, 0);

-- name: GetPrivacyNoticeEmployeeOfAccount :one
-- The employee of the token account (privacy-notice BR12). A cancelled employee has no account (the check
-- `employees_account_required_check`), so the filter only keeps the live row.
SELECT id, employee_number
FROM employees
WHERE account_id = @account_id::text AND status <> 'CANCELLED'
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: GetCurrentPrivacyNoticeVersion :one
-- BR13: the current version of an employee is the latest published version of its audience, material or minor,
-- published on or before the business date by the local date of `zone`. The audience rule is the one of
-- GetPrivacyNoticeStatusRow: the company and, when the version lists employee types, the type.
SELECT v.id, COALESCE(v.version_no, 0)::int AS version_no, v.title, v.body, v.published_at,
       COALESCE(v.content_hash, '')::text AS content_hash
FROM privacy_notice_versions v
WHERE v.status = 'PUBLISHED'
  AND (v.published_at AT TIME ZONE @zone::text)::date <= @business_date::date
  AND EXISTS (
      SELECT 1 FROM privacy_notice_version_companies c
      WHERE c.version_id = v.id AND c.company_id = @company_id::text)
  AND (NOT EXISTS (SELECT 1 FROM privacy_notice_version_employee_types t WHERE t.version_id = v.id)
       OR EXISTS (
           SELECT 1 FROM privacy_notice_version_employee_types t
           WHERE t.version_id = v.id AND t.employee_type_id = @employee_type_id::text))
ORDER BY v.published_at DESC, v.version_no DESC
LIMIT 1;

-- name: GetPrivacyNoticeAckOfVersion :one
SELECT id, version_id, content_hash, acknowledged_at
FROM privacy_notice_acknowledgements
WHERE employee_id = @employee_id::text AND version_id = @version_id::text;

-- name: InsertPrivacyNoticeAck :one
-- BR14, D14: the unique key (employee, version) turns a parallel insert into no row, never an error. The hash
-- trigger refuses a hash that is not the one of the published version.
INSERT INTO privacy_notice_acknowledgements (employee_id, version_id, content_hash, account_id)
VALUES (@employee_id::text, @version_id::text, @content_hash::text, @account_id::text)
ON CONFLICT (employee_id, version_id) DO NOTHING
RETURNING id, version_id, content_hash, acknowledged_at;
