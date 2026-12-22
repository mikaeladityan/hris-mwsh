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
