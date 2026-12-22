-- Own announcements (the self-service reads). Every statement starts at the own recipient rows of one employee (S05).
-- The visible version of an announcement is its latest version that is PUBLISHED, EXPIRED, or ARCHIVED. A DRAFT or
-- SCHEDULED correction and a SUPERSEDED version are never visible (AC47). An ARCHIVED latest version hides the whole
-- announcement, so the outer filter keeps PUBLISHED and EXPIRED only.

-- name: GetEmployeeIDByAccount :one
SELECT id FROM employees WHERE account_id = @account_id;

-- name: ListOwnAnnouncements :many
-- Served by announcement_recipients_employee_id_announcement_id_idx for the own rows, announcement_versions_announcement_id_number_idx
-- for the visible version, and announcement_acknowledgements_recipient_id_version_id_key for the own acknowledgement.
-- The order key holds the computed `pending`, so the own rows are sorted in memory; a LIMIT keeps only the first
-- take + 1 rows (top-N), never the whole feed.
SELECT feed.announcement_id,
       feed.version_id,
       feed.version_number,
       feed.title,
       feed.status,
       feed.ack_required,
       feed.due_date,
       feed.published_at,
       feed.acknowledged_at,
       feed.pending,
       (feed.pending AND feed.due_date IS NOT NULL AND feed.due_date < sqlc.arg(today)::date)::boolean AS overdue
FROM (
    SELECT r.announcement_id,
           v.id AS version_id,
           v.number AS version_number,
           v.title,
           v.status::text AS status,
           v.ack_required,
           v.due_date,
           v.published_at,
           a.acknowledged_at,
           (v.status = 'PUBLISHED' AND v.ack_required AND a.id IS NULL)::boolean AS pending
    FROM announcement_recipients r
    CROSS JOIN LATERAL (
        SELECT av.id, av.number, av.title, av.status, av.ack_required, av.due_date, av.published_at
        FROM announcement_versions av
        WHERE av.announcement_id = r.announcement_id
          AND av.status IN ('PUBLISHED', 'EXPIRED', 'ARCHIVED')
        ORDER BY av.number DESC
        LIMIT 1
    ) v
    -- A lateral probe with LIMIT 1 reads the own acknowledgement by its unique key (recipient_id, version_id) and
    -- cannot become a hash join that scans the acknowledgements of other employees.
    LEFT JOIN LATERAL (
        SELECT ak.id, ak.acknowledged_at
        FROM announcement_acknowledgements ak
        WHERE ak.recipient_id = r.id AND ak.version_id = v.id
        LIMIT 1
    ) a ON true
    WHERE r.employee_id = sqlc.arg(employee_id)
      AND v.status IN ('PUBLISHED', 'EXPIRED')
) feed
WHERE (NOT sqlc.arg(pending_only)::boolean OR feed.pending)
  AND (NOT sqlc.arg(has_cursor)::boolean
       OR (feed.pending::int, feed.published_at, feed.announcement_id)
          < (sqlc.arg(cursor_pending)::int, sqlc.arg(cursor_published_at)::timestamptz, sqlc.arg(cursor_announcement_id)::text))
ORDER BY feed.pending DESC, feed.published_at DESC, feed.announcement_id DESC
LIMIT sqlc.arg(row_limit);

-- name: GetOwnAnnouncement :one
-- One own row with the text of the visible version. No row: the account has no employee, the announcement is not
-- own, or it has no visible version. The caller answers the same 404 for all three (AC32).
SELECT r.announcement_id,
       v.id AS version_id,
       v.number AS version_number,
       v.title,
       v.body,
       v.status::text AS status,
       v.ack_required,
       v.due_date,
       v.published_at,
       v.display_ends_at,
       v.content_hash::text AS content_hash,
       a.acknowledged_at,
       (v.status = 'PUBLISHED' AND v.ack_required AND a.id IS NULL)::boolean AS pending,
       (v.status = 'PUBLISHED' AND v.ack_required AND a.id IS NULL AND v.due_date IS NOT NULL
           AND v.due_date < sqlc.arg(today)::date)::boolean AS overdue
FROM announcement_recipients r
CROSS JOIN LATERAL (
    SELECT av.id, av.number, av.title, av.body, av.status, av.ack_required, av.due_date, av.published_at,
           av.display_ends_at, av.content_hash
    FROM announcement_versions av
    WHERE av.announcement_id = r.announcement_id
      AND av.status IN ('PUBLISHED', 'EXPIRED', 'ARCHIVED')
    ORDER BY av.number DESC
    LIMIT 1
) v
LEFT JOIN LATERAL (
    SELECT ak.id, ak.acknowledged_at
    FROM announcement_acknowledgements ak
    WHERE ak.recipient_id = r.id AND ak.version_id = v.id
    LIMIT 1
) a ON true
WHERE r.employee_id = sqlc.arg(employee_id)
  AND r.announcement_id = sqlc.arg(announcement_id)
  AND v.status IN ('PUBLISHED', 'EXPIRED');
