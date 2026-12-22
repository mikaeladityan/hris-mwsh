-- Announcement module, HR side (docs/modules/announcement/data.md → Queries). The reads of T15 (the HR list, the
-- recipient page, the counts) and the employee side (platform/announcementread) are not here.
-- Lock order (flow.md): the advisory lock of the request key, then the announcements row FOR UPDATE, then the version row.
-- Timestamps of these tables are TIMESTAMPTZ; updated_at has no default, so every UPDATE sets it.

-- ── locks and idempotency requests (BR14, S11) ───────────────────────────────

-- name: LockRequestKey :exec
-- Lock step 1. The namespace is LockNamespaceRequest (the registry row 7_310_001); the key is the request key.
SELECT pg_advisory_xact_lock(sqlc.arg(namespace)::int, hashtext(sqlc.arg(request_key)::text));

-- name: GetRequest :one
SELECT actor_account_id, idempotency_key, request_hash, action, announcement_id, version_id, created_at
FROM announcement_requests
WHERE actor_account_id = sqlc.arg(actor_account_id)::text AND idempotency_key = sqlc.arg(idempotency_key)::text;

-- name: InsertRequest :exec
-- Runs in the same transaction as the effect, under the request lock, so a primary key violation is a bug.
INSERT INTO announcement_requests (actor_account_id, idempotency_key, request_hash, action, announcement_id, version_id)
VALUES (sqlc.arg(actor_account_id)::text, sqlc.arg(idempotency_key)::text, sqlc.arg(request_hash)::bytea,
        sqlc.arg(action)::text, sqlc.arg(announcement_id)::text, sqlc.arg(version_id)::text);

-- ── announcements ────────────────────────────────────────────────────────────

-- name: InsertAnnouncement :one
INSERT INTO announcements (audience_mode, all_companies, created_by_account_id, created_by_name, updated_at)
VALUES (sqlc.arg(audience_mode)::announcement_audience_mode, sqlc.arg(all_companies)::boolean,
        sqlc.arg(created_by_account_id)::text, sqlc.arg(created_by_name)::text, now())
RETURNING *;

-- name: GetAnnouncement :one
SELECT * FROM announcements WHERE id = sqlc.arg(id)::text;

-- name: GetAnnouncementForUpdate :one
-- Lock step 2: every transition of one announcement queues here.
SELECT * FROM announcements WHERE id = sqlc.arg(id)::text FOR UPDATE;

-- name: UpdateAnnouncementAudienceHeader :execrows
-- A draft audience edit. The audience triggers refuse the change after the recipients are fixed.
UPDATE announcements
SET audience_mode = sqlc.arg(audience_mode)::announcement_audience_mode,
    all_companies = sqlc.arg(all_companies)::boolean,
    updated_at = now()
WHERE id = sqlc.arg(id)::text AND recipients_fixed_at IS NULL;

-- name: DeleteAnnouncement :execrows
-- D11: only while the recipients are not fixed. The caller deletes the DRAFT version and the audience rows first.
DELETE FROM announcements WHERE id = sqlc.arg(id)::text AND recipients_fixed_at IS NULL;

-- name: ClaimRecipientSnapshot :execrows
-- BR8, AC49: 1 row = this request owns the snapshot; 0 rows = it exists (a correction, BR10). It runs under the
-- announcement row lock, so two first publishes cannot both claim.
UPDATE announcements
SET recipients_fixed_at = now(), recipients_fixed_date = sqlc.arg(business_date)::date, updated_at = now()
WHERE id = sqlc.arg(id)::text AND recipients_fixed_at IS NULL;

-- name: IsAnnouncementInScope :one
-- BR7, S05: the announcement is in scope when its audience has no company outside the allowed list, and an announcement
-- with no company filter (all_companies) needs the access to every company.
SELECT NOT (
    (a.all_companies AND NOT sqlc.arg(has_all_companies)::boolean)
    OR (NOT sqlc.arg(has_all_companies)::boolean AND EXISTS (
        SELECT 1 FROM announcement_audience_companies c
        WHERE c.announcement_id = a.id AND c.company_id <> ALL (sqlc.arg(company_ids)::text[])
    ))
)::boolean AS in_scope
FROM announcements a
WHERE a.id = sqlc.arg(id)::text;

-- ── versions ─────────────────────────────────────────────────────────────────

-- name: InsertVersion :one
-- The number is the next one of the announcement. The caller holds the announcement row lock; the unique key
-- (announcement_id, number) and the partial unique indexes are the backstop (BR4).
INSERT INTO announcement_versions (announcement_id, number, title, body, ack_required, due_date, display_ends_at, updated_at)
VALUES (
    sqlc.arg(announcement_id)::text,
    (SELECT COALESCE(max(number), 0) + 1 FROM announcement_versions WHERE announcement_id = sqlc.arg(announcement_id)::text),
    sqlc.arg(title)::text, sqlc.arg(body)::text, sqlc.arg(ack_required)::boolean,
    sqlc.narg(due_date)::date, sqlc.narg(display_ends_at)::timestamptz, now()
)
RETURNING *;

-- name: GetVersion :one
SELECT * FROM announcement_versions WHERE id = sqlc.arg(id)::text AND announcement_id = sqlc.arg(announcement_id)::text;

-- name: GetVersionByNumber :one
SELECT * FROM announcement_versions
WHERE announcement_id = sqlc.arg(announcement_id)::text AND number = sqlc.arg(number)::int;

-- name: GetCurrentPublishedVersion :one
-- BR4: the current version is the latest PUBLISHED one (a SCHEDULED or DRAFT correction is never current).
SELECT * FROM announcement_versions
WHERE announcement_id = sqlc.arg(announcement_id)::text AND status = 'PUBLISHED';

-- name: GetOpenVersion :one
-- The DRAFT or SCHEDULED version beyond the published one (at most one: announcement_versions_one_open_draft).
SELECT * FROM announcement_versions
WHERE announcement_id = sqlc.arg(announcement_id)::text AND status IN ('DRAFT', 'SCHEDULED');

-- name: ListVersions :many
SELECT * FROM announcement_versions
WHERE announcement_id = sqlc.arg(announcement_id)::text
ORDER BY number DESC;

-- name: UpdateVersionDraft :one
-- D12: 0 rows = the version is not a DRAFT (409 NOT_DRAFT). The guard trigger is the second barrier.
UPDATE announcement_versions
SET title = sqlc.arg(title)::text, body = sqlc.arg(body)::text, ack_required = sqlc.arg(ack_required)::boolean,
    due_date = sqlc.narg(due_date)::date, display_ends_at = sqlc.narg(display_ends_at)::timestamptz, updated_at = now()
WHERE id = sqlc.arg(id)::text AND status = 'DRAFT'
RETURNING *;

-- name: DeleteDraftVersion :execrows
-- D11: only a DRAFT is deleted.
DELETE FROM announcement_versions WHERE id = sqlc.arg(id)::text AND status = 'DRAFT';

-- name: TransitionVersion :one
-- D12: one conditional UPDATE for every transition of flow.md. 0 rows = 409 INVALID_TRANSITION. The publish sets the
-- hash with the same expression as the check content_hash_matches_content, so the Go code never builds the hash.
-- Arguments by target: SCHEDULED needs publish_at; PUBLISHED needs display_ends_at and settings_versions (published_at
-- defaults to now()); EXPIRED takes ended_at (the job time, or now()); DRAFT clears publish_at. The guard trigger
-- refuses a field that a pair must not change.
UPDATE announcement_versions
SET status = sqlc.arg(to_status)::announcement_version_status,
    publish_at = CASE
        WHEN sqlc.arg(to_status)::announcement_version_status = 'SCHEDULED' THEN sqlc.narg(publish_at)::timestamptz
        WHEN sqlc.arg(to_status)::announcement_version_status = 'DRAFT' THEN NULL
        ELSE publish_at END,
    published_at = CASE WHEN sqlc.arg(to_status)::announcement_version_status = 'PUBLISHED'
        THEN COALESCE(sqlc.narg(published_at)::timestamptz, now()) ELSE published_at END,
    content_hash = CASE WHEN sqlc.arg(to_status)::announcement_version_status = 'PUBLISHED'
        THEN encode(sha256(convert_to(jsonb_build_array(title, body)::text, 'UTF8')), 'hex') ELSE content_hash END,
    display_ends_at = CASE WHEN sqlc.arg(to_status)::announcement_version_status = 'PUBLISHED'
        THEN sqlc.narg(display_ends_at)::timestamptz ELSE display_ends_at END,
    settings_versions = CASE WHEN sqlc.arg(to_status)::announcement_version_status = 'PUBLISHED'
        THEN sqlc.narg(settings_versions)::jsonb ELSE settings_versions END,
    ended_at = CASE WHEN sqlc.arg(to_status)::announcement_version_status = 'EXPIRED'
        THEN COALESCE(sqlc.narg(ended_at)::timestamptz, now()) ELSE ended_at END,
    updated_at = now()
WHERE id = sqlc.arg(id)::text AND status = sqlc.arg(from_status)::announcement_version_status
RETURNING *;

-- name: SupersedeCurrent :execrows
-- Runs before the new version turns PUBLISHED, in the same transaction (the partial unique one_published needs it).
UPDATE announcement_versions
SET status = 'SUPERSEDED', updated_at = now()
WHERE announcement_id = sqlc.arg(announcement_id)::text AND status = 'PUBLISHED';

-- name: ListDueScheduledVersions :many
-- The schedule job (flow.md → Jobs): a bounded batch, oldest first. Served by announcement_versions_publish_at_idx.
SELECT id, announcement_id, publish_at FROM announcement_versions
WHERE status = 'SCHEDULED' AND publish_at <= sqlc.arg(now)::timestamptz
ORDER BY publish_at, id
LIMIT sqlc.arg(row_limit)::int;

-- name: ListDueExpiredVersions :many
-- The expiry job: a bounded batch, oldest first. Served by announcement_versions_display_ends_at_idx.
SELECT id, announcement_id, display_ends_at FROM announcement_versions
WHERE status = 'PUBLISHED' AND display_ends_at <= sqlc.arg(now)::timestamptz
ORDER BY display_ends_at, id
LIMIT sqlc.arg(row_limit)::int;

-- name: GetScheduler :one
-- The account that scheduled the version: the latest `schedule` request row of that version (DD4).
SELECT r.actor_account_id, a.email
FROM announcement_requests r
JOIN accounts a ON a.id = r.actor_account_id
WHERE r.version_id = sqlc.arg(version_id)::text AND r.action = 'schedule'
ORDER BY r.created_at DESC
LIMIT 1;

-- name: GetEffectiveTemplate :one
-- The template version that applies on a business date (Settings templates, DD3). No row: the template has no version.
SELECT title, body FROM template_versions
WHERE template_key = sqlc.arg(template_key)::text AND cancelled_at IS NULL
  AND effective_from <= sqlc.arg(on_date)::date AND (effective_to IS NULL OR effective_to > sqlc.arg(on_date)::date)
ORDER BY effective_from DESC
LIMIT 1;

-- ── audience ─────────────────────────────────────────────────────────────────

-- name: GetAudience :one
-- The audience of an announcement in one statement (D09): the header and the six lists.
SELECT a.audience_mode, a.all_companies,
       ARRAY(SELECT company_id FROM announcement_audience_companies WHERE announcement_id = a.id ORDER BY company_id)::text[] AS company_ids,
       ARRAY(SELECT employee_type_id FROM announcement_audience_employee_types WHERE announcement_id = a.id ORDER BY employee_type_id)::text[] AS employee_type_ids,
       ARRAY(SELECT division_id FROM announcement_audience_divisions WHERE announcement_id = a.id ORDER BY division_id)::text[] AS division_ids,
       ARRAY(SELECT position_id FROM announcement_audience_positions WHERE announcement_id = a.id ORDER BY position_id)::text[] AS position_ids,
       ARRAY(SELECT location_id FROM announcement_audience_locations WHERE announcement_id = a.id ORDER BY location_id)::text[] AS location_ids,
       ARRAY(SELECT employee_id FROM announcement_audience_employees WHERE announcement_id = a.id ORDER BY employee_id)::text[] AS employee_ids
FROM announcements a
WHERE a.id = sqlc.arg(id)::text;

-- name: InsertAudienceCompanies :exec
INSERT INTO announcement_audience_companies (announcement_id, company_id)
SELECT sqlc.arg(announcement_id)::text, unnest(sqlc.arg(company_ids)::text[]);

-- name: InsertAudienceEmployeeTypes :exec
INSERT INTO announcement_audience_employee_types (announcement_id, employee_type_id)
SELECT sqlc.arg(announcement_id)::text, unnest(sqlc.arg(employee_type_ids)::text[]);

-- name: InsertAudienceDivisions :exec
INSERT INTO announcement_audience_divisions (announcement_id, division_id)
SELECT sqlc.arg(announcement_id)::text, unnest(sqlc.arg(division_ids)::text[]);

-- name: InsertAudiencePositions :exec
INSERT INTO announcement_audience_positions (announcement_id, position_id)
SELECT sqlc.arg(announcement_id)::text, unnest(sqlc.arg(position_ids)::text[]);

-- name: InsertAudienceLocations :exec
INSERT INTO announcement_audience_locations (announcement_id, location_id)
SELECT sqlc.arg(announcement_id)::text, unnest(sqlc.arg(location_ids)::text[]);

-- name: InsertAudienceEmployees :exec
INSERT INTO announcement_audience_employees (announcement_id, employee_id)
SELECT sqlc.arg(announcement_id)::text, unnest(sqlc.arg(employee_ids)::text[]);

-- name: DeleteAudienceCompanies :exec
DELETE FROM announcement_audience_companies WHERE announcement_id = sqlc.arg(announcement_id)::text;

-- name: DeleteAudienceEmployeeTypes :exec
DELETE FROM announcement_audience_employee_types WHERE announcement_id = sqlc.arg(announcement_id)::text;

-- name: DeleteAudienceDivisions :exec
DELETE FROM announcement_audience_divisions WHERE announcement_id = sqlc.arg(announcement_id)::text;

-- name: DeleteAudiencePositions :exec
DELETE FROM announcement_audience_positions WHERE announcement_id = sqlc.arg(announcement_id)::text;

-- name: DeleteAudienceLocations :exec
DELETE FROM announcement_audience_locations WHERE announcement_id = sqlc.arg(announcement_id)::text;

-- name: DeleteAudienceEmployees :exec
DELETE FROM announcement_audience_employees WHERE announcement_id = sqlc.arg(announcement_id)::text;

-- name: ListCompanyIDsOfEmployees :many
-- BR27: the mode "employees" derives the audience companies from the listed employees. A listed id that is missing
-- from the result is unknown (404, the same body as out of scope, AC46).
SELECT id, company_id FROM employees WHERE id = ANY (sqlc.arg(employee_ids)::text[]);

-- name: SearchEmployeesInScope :many
-- The employee lookup (BR27). A company outside the list is never returned; has_all_companies lifts the filter.
-- The caller escapes the wildcards of search. Served by the trigram indexes of 00006_employee.sql.
SELECT e.id, e.employee_number, e.full_name, e.status, c.id AS company_id, c.code AS company_code, c.legal_name AS company_name
FROM employees e
JOIN companies c ON c.id = e.company_id
WHERE (sqlc.arg(has_all_companies)::boolean OR e.company_id = ANY (sqlc.arg(company_ids)::text[]))
  AND (e.full_name ILIKE '%' || sqlc.arg(search)::text || '%' OR e.employee_number ILIKE '%' || sqlc.arg(search)::text || '%')
ORDER BY e.full_name, e.id
LIMIT sqlc.arg(take)::int;

-- name: CountRecipients :one
-- The stored recipient count of an announcement (audience count with announcement_id). Served by the unique key
-- (announcement_id, employee_id).
SELECT count(*)::int FROM announcement_recipients WHERE announcement_id = sqlc.arg(announcement_id)::text;

-- ── recipients (BR8, BR9) ────────────────────────────────────────────────────

-- name: InsertRecipients :execrows
-- Only after a successful claim. No ON CONFLICT: a unique violation means a bug and fails the transaction.
INSERT INTO announcement_recipients (announcement_id, employee_id)
SELECT sqlc.arg(announcement_id)::text, unnest(sqlc.arg(employee_ids)::text[]);

-- name: ListRecipientAccountIDs :many
-- The publish fan-out job: one chunk after a recipient id (keyset), ids only in the job args (J04). An employee with
-- no account cannot be a recipient (CANCELLED only), but the filter keeps the result safe.
SELECT r.id AS recipient_id, e.account_id::text AS account_id
FROM announcement_recipients r
JOIN employees e ON e.id = r.employee_id
WHERE r.announcement_id = sqlc.arg(announcement_id)::text
  AND r.id > sqlc.arg(after_recipient_id)::text
  AND e.account_id IS NOT NULL
ORDER BY r.id
LIMIT sqlc.arg(row_limit)::int;

-- ── HR reads (T15) ───────────────────────────────────────────────────────────

-- name: ListAnnouncements :many
-- The HR list in one statement (D09). The shown version is the latest PUBLISHED, EXPIRED, or ARCHIVED one; an
-- announcement with none shows its only open version. SUPERSEDED is never shown. The scope filter is the one of
-- IsAnnouncementInScope (BR7, BR24). The sort columns come from a whitelist of CASE branches (D05); the id is the
-- tie-break. `ack_counted` is false for a version that does not require acknowledgement: its `ack_count` is then
-- null on the wire (A5).
WITH shown AS (
    SELECT a.id, sv.title, sv.number AS version_number, sv.status, sv.published_at, a.created_by_name,
           GREATEST(a.updated_at, sv.updated_at)::timestamptz AS updated_at,
           a.audience_mode, a.all_companies,
           (SELECT count(*) FROM announcement_recipients r WHERE r.announcement_id = a.id)::int AS recipient_count,
           (sv.ack_required AND sv.status IN ('PUBLISHED', 'EXPIRED', 'ARCHIVED'))::boolean AS ack_counted,
           (CASE WHEN sv.ack_required AND sv.status IN ('PUBLISHED', 'EXPIRED', 'ARCHIVED')
                THEN (SELECT count(*) FROM announcement_acknowledgements k WHERE k.version_id = sv.id) ELSE 0 END)::int AS ack_count,
           (SELECT coalesce(jsonb_agg(jsonb_build_object('id', c.id, 'code', c.code, 'name', c.legal_name) ORDER BY c.code), '[]'::jsonb)
              FROM announcement_audience_companies ac JOIN companies c ON c.id = ac.company_id
             WHERE ac.announcement_id = a.id)::jsonb AS companies,
           (SELECT count(*) FROM announcement_audience_employee_types x WHERE x.announcement_id = a.id)::int AS employee_type_count,
           (SELECT count(*) FROM announcement_audience_divisions x WHERE x.announcement_id = a.id)::int AS division_count,
           (SELECT count(*) FROM announcement_audience_positions x WHERE x.announcement_id = a.id)::int AS position_count,
           (SELECT count(*) FROM announcement_audience_locations x WHERE x.announcement_id = a.id)::int AS location_count,
           (SELECT count(*) FROM announcement_audience_employees x WHERE x.announcement_id = a.id)::int AS employee_count
    FROM announcements a
    CROSS JOIN LATERAL (
        SELECT v.* FROM announcement_versions v
        WHERE v.announcement_id = a.id
        ORDER BY (v.status IN ('PUBLISHED', 'EXPIRED', 'ARCHIVED')) DESC, v.number DESC
        LIMIT 1
    ) sv
    WHERE NOT (
            (a.all_companies AND NOT sqlc.arg(has_all_companies)::boolean)
            OR (NOT sqlc.arg(has_all_companies)::boolean AND EXISTS (
                SELECT 1 FROM announcement_audience_companies c
                WHERE c.announcement_id = a.id AND c.company_id <> ALL (sqlc.arg(company_ids)::text[])
            ))
        )
      AND (sqlc.narg(status)::announcement_version_status IS NULL OR sv.status = sqlc.narg(status)::announcement_version_status)
      AND (sqlc.narg(company_id)::text IS NULL OR EXISTS (
            SELECT 1 FROM announcement_audience_companies f
            WHERE f.announcement_id = a.id AND f.company_id = sqlc.narg(company_id)::text
        ))
)
SELECT shown.*, count(*) OVER ()::int AS total
FROM shown
ORDER BY
    CASE WHEN sqlc.arg(sort_by)::text = 'title' AND sqlc.arg(sort_order)::text = 'asc' THEN title END ASC,
    CASE WHEN sqlc.arg(sort_by)::text = 'title' AND sqlc.arg(sort_order)::text = 'desc' THEN title END DESC,
    CASE WHEN sqlc.arg(sort_by)::text = 'published_at' AND sqlc.arg(sort_order)::text = 'asc' THEN published_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_by)::text = 'published_at' AND sqlc.arg(sort_order)::text = 'desc' THEN published_at END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_by)::text = 'updated_at' AND sqlc.arg(sort_order)::text = 'asc' THEN updated_at END ASC,
    CASE WHEN sqlc.arg(sort_by)::text = 'updated_at' AND sqlc.arg(sort_order)::text = 'desc' THEN updated_at END DESC,
    id
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: GetAudienceDetail :one
-- The audience with names, in one statement (D09). Each list is a JSON array sorted by its name.
SELECT a.audience_mode, a.all_companies,
       (SELECT coalesce(jsonb_agg(jsonb_build_object('id', c.id, 'code', c.code, 'name', c.legal_name) ORDER BY c.code), '[]'::jsonb)
          FROM announcement_audience_companies x JOIN companies c ON c.id = x.company_id WHERE x.announcement_id = a.id)::jsonb AS companies,
       (SELECT coalesce(jsonb_agg(jsonb_build_object('id', i.id, 'name', i.name) ORDER BY i.name, i.id), '[]'::jsonb)
          FROM announcement_audience_employee_types x JOIN reference_list_items i ON i.kind = x.employee_type_kind AND i.id = x.employee_type_id
         WHERE x.announcement_id = a.id)::jsonb AS employee_types,
       (SELECT coalesce(jsonb_agg(jsonb_build_object('id', d.id, 'name', d.name) ORDER BY d.name, d.id), '[]'::jsonb)
          FROM announcement_audience_divisions x JOIN divisions d ON d.id = x.division_id WHERE x.announcement_id = a.id)::jsonb AS divisions,
       (SELECT coalesce(jsonb_agg(jsonb_build_object('id', p.id, 'name', p.name) ORDER BY p.name, p.id), '[]'::jsonb)
          FROM announcement_audience_positions x JOIN positions p ON p.id = x.position_id WHERE x.announcement_id = a.id)::jsonb AS positions,
       (SELECT coalesce(jsonb_agg(jsonb_build_object('id', l.id, 'name', l.name) ORDER BY l.name, l.id), '[]'::jsonb)
          FROM announcement_audience_locations x JOIN locations l ON l.id = x.location_id WHERE x.announcement_id = a.id)::jsonb AS locations,
       (SELECT coalesce(jsonb_agg(jsonb_build_object('id', e.id, 'employee_number', e.employee_number, 'full_name', e.full_name)
                                  ORDER BY e.employee_number, e.id), '[]'::jsonb)
          FROM announcement_audience_employees x JOIN employees e ON e.id = x.employee_id WHERE x.announcement_id = a.id)::jsonb AS employees
FROM announcements a
WHERE a.id = sqlc.arg(id)::text;

-- name: CountVersionAcks :one
-- The acknowledgements of one version. Served by announcement_acknowledgements_version_id_recipient_id_idx.
SELECT count(*)::int FROM announcement_acknowledgements WHERE version_id = sqlc.arg(version_id)::text;

-- name: ListRecipientsForVersion :many
-- The recipient table of #13 for one version (BR8). `status` is pending (no acknowledgement of this version),
-- acknowledged, or null for both. `overdue`: the due date passed on the business date and the row is pending.
-- Sorted by the employee number, then the recipient id (a stable tie-break).
SELECT e.id AS employee_id, e.employee_number, e.full_name, e.status AS employee_status,
       k.acknowledged_at,
       (sqlc.narg(due_date)::date IS NOT NULL AND sqlc.arg(business_date)::date > sqlc.narg(due_date)::date AND k.id IS NULL)::boolean AS overdue
FROM announcement_recipients r
JOIN employees e ON e.id = r.employee_id
LEFT JOIN announcement_acknowledgements k ON k.recipient_id = r.id AND k.version_id = sqlc.arg(version_id)::text
WHERE r.announcement_id = sqlc.arg(announcement_id)::text
  AND (sqlc.narg(status)::text IS NULL
       OR (sqlc.narg(status)::text = 'pending' AND k.id IS NULL)
       OR (sqlc.narg(status)::text = 'acknowledged' AND k.id IS NOT NULL))
ORDER BY e.employee_number, r.id
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountRecipientsForVersion :one
-- The total of ListRecipientsForVersion with the same filter.
SELECT count(*)::int
FROM announcement_recipients r
LEFT JOIN announcement_acknowledgements k ON k.recipient_id = r.id AND k.version_id = sqlc.arg(version_id)::text
WHERE r.announcement_id = sqlc.arg(announcement_id)::text
  AND (sqlc.narg(status)::text IS NULL
       OR (sqlc.narg(status)::text = 'pending' AND k.id IS NULL)
       OR (sqlc.narg(status)::text = 'acknowledged' AND k.id IS NOT NULL));

-- ── reminders (BR22) ─────────────────────────────────────────────────────────

-- name: ListDueReminders :many
-- Pending recipients of PUBLISHED versions that require acknowledgement, whose due date minus an offset is the
-- business date, that are ACTIVE, and that got no reminder for this offset yet. The job decides the hour (AC56).
SELECT v.id AS version_id, v.announcement_id, v.number AS version_number, v.title, v.due_date,
       r.id AS recipient_id, o.offset_days::int AS offset_days, e.account_id::text AS account_id
FROM announcement_versions v
CROSS JOIN LATERAL unnest(sqlc.arg(offsets)::int[]) AS o(offset_days)
JOIN announcement_recipients r ON r.announcement_id = v.announcement_id
JOIN employees e ON e.id = r.employee_id
WHERE v.status = 'PUBLISHED'
  AND v.ack_required
  AND v.due_date IS NOT NULL
  AND v.due_date - o.offset_days = sqlc.arg(business_date)::date
  AND e.status = 'ACTIVE'
  AND e.account_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM announcement_acknowledgements k WHERE k.version_id = v.id AND k.recipient_id = r.id)
  AND NOT EXISTS (
      SELECT 1 FROM announcement_reminders m
      WHERE m.version_id = v.id AND m.recipient_id = r.id AND m.offset_days = o.offset_days
  )
ORDER BY v.id, r.id, o.offset_days
LIMIT sqlc.arg(row_limit)::int;

-- name: InsertReminder :execrows
-- 1 row = this run owns the reminder and sends it; 0 rows = it was sent already.
INSERT INTO announcement_reminders (version_id, recipient_id, offset_days)
VALUES (sqlc.arg(version_id)::text, sqlc.arg(recipient_id)::text, sqlc.arg(offset_days)::int)
ON CONFLICT (version_id, recipient_id, offset_days) DO NOTHING;
