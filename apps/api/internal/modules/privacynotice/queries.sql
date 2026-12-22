-- Privacy notice module queries (docs/modules/privacy-notice/data.md). sqlc turns each `-- name:` block into a Go
-- function. A list takes the company scope as `scope_all` and `scope_company_ids` (ADR 0035): a version is visible
-- when every company of its audience is in the scope of the actor (BR18).

-- Reference checks ----------------------------------------------------------------------------------------

-- name: ListCompaniesByIDs :many
SELECT id, legal_name FROM companies WHERE id = ANY(@ids::text[]) ORDER BY legal_name ASC, id ASC;

-- name: CountActiveListItems :one
-- How many of the ids are active items of the list kind (employee_type, privacy_change_category).
SELECT count(*) FROM reference_list_items WHERE kind = @kind::text AND active AND id = ANY(@ids::text[]);

-- Versions ------------------------------------------------------------------------------------------------

-- name: InsertVersion :one
INSERT INTO privacy_notice_versions (title, body, author_account_id, updated_at)
VALUES (@title, @body, @author_account_id, now())
RETURNING id;

-- name: GetVersionRow :one
SELECT v.id, v.version_no, v.title, v.body, v.status, v.submit_round, v.material, v.content_hash, v.author_account_id,
       v.submitted_at, v.published_at, v.workflow_version_id, v.created_at, v.updated_at
FROM privacy_notice_versions v
WHERE v.id = @id;

-- name: LockVersionForUpdate :one
-- The row lock of a delete. A submit takes the same row, so the two cannot interleave (BR2).
SELECT id, version_no, status FROM privacy_notice_versions WHERE id = @id FOR UPDATE;

-- name: UpdateDraftVersion :one
-- The conditional update of an edit (D12, BR2): it matches only a DRAFT, so a version that was submitted or
-- published first is untouched and the caller gets no row. A nil text keeps the column. The row stays locked
-- until the transaction ends, so the audience change that follows cannot race a submit.
UPDATE privacy_notice_versions
SET title = COALESCE(sqlc.narg(title)::text, title),
    body = COALESCE(sqlc.narg(body)::text, body),
    updated_at = now()
WHERE id = @id AND status = 'DRAFT'
RETURNING id;

-- name: DeleteVersion :execrows
-- Only a draft that was never submitted (D11). The RESTRICT foreign keys of the step rows refuse the rest.
DELETE FROM privacy_notice_versions WHERE id = @id AND status = 'DRAFT' AND version_no IS NULL;

-- name: ListVersions :many
-- One row per version of the scope, newest first (a never-submitted draft has no number, so it sorts by creation).
SELECT v.id, v.version_no, v.title, v.status, v.material, v.published_at, v.created_at
FROM privacy_notice_versions v
WHERE NOT EXISTS (
        SELECT 1 FROM privacy_notice_version_companies c
        WHERE c.version_id = v.id AND NOT (@scope_all::boolean OR c.company_id = ANY(@scope_company_ids::text[])))
  AND (sqlc.narg(status)::privacy_notice_status IS NULL OR v.status = sqlc.narg(status)::privacy_notice_status)
  AND (sqlc.narg(company_id)::text IS NULL OR EXISTS (
        SELECT 1 FROM privacy_notice_version_companies c WHERE c.version_id = v.id AND c.company_id = sqlc.narg(company_id)::text))
  AND (sqlc.narg(search)::text IS NULL OR v.title ILIKE '%' || sqlc.narg(search)::text || '%')
ORDER BY v.created_at DESC, v.id DESC
LIMIT @page_size OFFSET @page_offset;

-- name: CountVersions :one
SELECT count(*)
FROM privacy_notice_versions v
WHERE NOT EXISTS (
        SELECT 1 FROM privacy_notice_version_companies c
        WHERE c.version_id = v.id AND NOT (@scope_all::boolean OR c.company_id = ANY(@scope_company_ids::text[])))
  AND (sqlc.narg(status)::privacy_notice_status IS NULL OR v.status = sqlc.narg(status)::privacy_notice_status)
  AND (sqlc.narg(company_id)::text IS NULL OR EXISTS (
        SELECT 1 FROM privacy_notice_version_companies c WHERE c.version_id = v.id AND c.company_id = sqlc.narg(company_id)::text))
  AND (sqlc.narg(search)::text IS NULL OR v.title ILIKE '%' || sqlc.narg(search)::text || '%');

-- Audience and categories ---------------------------------------------------------------------------------
-- The service writes these rows only while the version is a DRAFT: it holds the row lock of UpdateDraftVersion
-- (or of the insert) when it calls them (BR2). No trigger guards them (data.md).

-- name: InsertVersionCompanies :exec
INSERT INTO privacy_notice_version_companies (version_id, company_id)
SELECT @version_id::text, unnest(@company_ids::text[]);

-- name: InsertVersionEmployeeTypes :exec
INSERT INTO privacy_notice_version_employee_types (version_id, employee_type_id)
SELECT @version_id::text, unnest(@employee_type_ids::text[]);

-- name: InsertVersionCategories :exec
INSERT INTO privacy_notice_version_categories (version_id, category_id)
SELECT @version_id::text, unnest(@category_ids::text[]);

-- name: DeleteVersionCompanies :exec
DELETE FROM privacy_notice_version_companies WHERE version_id = @version_id;

-- name: DeleteVersionEmployeeTypes :exec
DELETE FROM privacy_notice_version_employee_types WHERE version_id = @version_id;

-- name: DeleteVersionCategories :exec
DELETE FROM privacy_notice_version_categories WHERE version_id = @version_id;

-- name: ListAudienceCompanies :many
-- The companies of several versions in one read (no query per row, D09).
SELECT c.version_id, c.company_id, co.legal_name AS company_name
FROM privacy_notice_version_companies c
JOIN companies co ON co.id = c.company_id
WHERE c.version_id = ANY(@version_ids::text[])
ORDER BY c.version_id ASC, co.legal_name ASC, c.company_id ASC;

-- name: ListAudienceEmployeeTypes :many
SELECT t.version_id, t.employee_type_id, i.name AS type_name
FROM privacy_notice_version_employee_types t
JOIN reference_list_items i ON i.kind = t.employee_type_kind AND i.id = t.employee_type_id
WHERE t.version_id = ANY(@version_ids::text[])
ORDER BY t.version_id ASC, i.name ASC, t.employee_type_id ASC;

-- name: ListVersionCategoryRows :many
SELECT c.version_id, c.category_id, i.code AS category_code, i.name AS category_name
FROM privacy_notice_version_categories c
JOIN reference_list_items i ON i.kind = c.category_kind AND i.id = c.category_id
WHERE c.version_id = ANY(@version_ids::text[])
ORDER BY c.version_id ASC, i.name ASC, c.category_id ASC;

-- Submit (T24) --------------------------------------------------------------------------------------------

-- name: TakeCounterLock :exec
-- Transaction-scoped advisory lock of the version counter (namespace 7_308_003 of the registry; the second key is 0).
-- The first submit of a version takes it before it reads the counter (BR1).
SELECT pg_advisory_xact_lock(@namespace::int, 0);

-- name: NextVersionNumber :one
-- Atomic increment of the one counter row (D08). The row comes from 00017. The lock above orders the submits.
UPDATE privacy_notice_counter SET last_no = last_no + 1 WHERE singleton RETURNING last_no;

-- name: TakeRequestLock :exec
-- Serializes two submits of one account and one idempotency key until the transaction ends (namespace 7_308_004).
SELECT pg_advisory_xact_lock(@namespace::int, hashtext(@request_key::text));

-- name: LockRequestAccount :exec
-- A key share lock on the account row before the insert into privacy_notice_requests, whose foreign key needs
-- the same lock. It keeps the order account row, request lock, request row, as Settings does (D14).
SELECT id FROM accounts WHERE id = @account_id FOR KEY SHARE;

-- name: GetRequest :one
SELECT account_id, idempotency_key, request_hash, version_id FROM privacy_notice_requests
WHERE account_id = @account_id AND idempotency_key = @idempotency_key;

-- name: InsertRequest :exec
INSERT INTO privacy_notice_requests (account_id, idempotency_key, request_hash, version_id)
VALUES (@account_id, @idempotency_key, @request_hash, @version_id);

-- name: HasPublishedVersionForCompanies :one
-- BR6: true when a published version other than `version_id` has at least one of the companies in its audience.
SELECT EXISTS (
    SELECT 1
    FROM privacy_notice_versions v
    JOIN privacy_notice_version_companies c ON c.version_id = v.id
    WHERE v.status = 'PUBLISHED' AND v.id <> @version_id::text AND c.company_id = ANY(@company_ids::text[])
);

-- name: SubmitDraftVersion :one
-- The conditional update of a submit (D12, BR2): only a DRAFT moves to IN_REVIEW. The number is set at the first
-- submit only (a draft that came back from a reject keeps it). The row stays locked until the commit.
UPDATE privacy_notice_versions
SET status = 'IN_REVIEW',
    version_no = COALESCE(version_no, sqlc.narg(version_no)::int),
    material = @material,
    content_hash = @content_hash,
    workflow_version_id = @workflow_version_id,
    submit_round = submit_round + 1,
    submitted_at = now(),
    updated_at = now()
WHERE id = @id AND status = 'DRAFT'
RETURNING version_no, submit_round, submitted_at;

-- name: InsertSteps :exec
-- BR3: the steps of the effective workflow version for one round, in one statement (D09). Every step starts
-- WAITING; only the first step has `due_at`, because only it is current. A step with no time limit has none.
INSERT INTO privacy_notice_steps (version_id, round, step_order, approver_permission, escalation_permission,
                                  time_limit_hours, status, due_at, author_account_id, updated_at)
SELECT @version_id::text, @round::int, (sqlc.arg(step_orders)::smallint[])[i], (sqlc.arg(approver_permissions)::text[])[i],
       NULLIF((sqlc.arg(escalation_permissions)::text[])[i], ''), NULLIF((sqlc.arg(time_limit_hours)::int[])[i], 0), 'WAITING',
       CASE WHEN (sqlc.arg(step_orders)::smallint[])[i] = @first_order::smallint AND (sqlc.arg(time_limit_hours)::int[])[i] > 0
            THEN now() + make_interval(hours => (sqlc.arg(time_limit_hours)::int[])[i]) END,
       @author_account_id::text, now()
FROM generate_series(1, cardinality(sqlc.arg(step_orders)::smallint[])) AS i;

-- name: GetStepDue :one
SELECT due_at FROM privacy_notice_steps WHERE version_id = @version_id AND round = @round AND step_order = @step_order;

-- name: GetAccountName :one
SELECT COALESCE(NULLIF(btrim(u.first_name || ' ' || COALESCE(u.last_name, '')), ''), a.email)::text AS name
FROM accounts a
LEFT JOIN users u ON u.account_id = a.id
WHERE a.id = @id;

-- name: GetEffectiveTemplateVersion :one
SELECT title, body
FROM template_versions
WHERE template_key = @template_key AND cancelled_at IS NULL
  AND effective_from <= @on_date::date AND (effective_to IS NULL OR effective_to > @on_date::date)
LIMIT 1;
