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
  AND (@scope_all::boolean OR EXISTS (SELECT 1 FROM privacy_notice_version_companies a WHERE a.version_id = v.id))
  AND (sqlc.narg(status)::privacy_notice_status IS NULL OR v.status = sqlc.narg(status)::privacy_notice_status)
  AND (sqlc.narg(company_id)::text IS NULL OR EXISTS (
        SELECT 1 FROM privacy_notice_version_companies c WHERE c.version_id = v.id AND c.company_id = sqlc.narg(company_id)::text))
  AND (sqlc.narg(search)::text IS NULL OR v.title ILIKE '%' || sqlc.narg(search)::text || '%')
  AND (NOT @waiting_only::boolean OR EXISTS (
        SELECT 1 FROM privacy_notice_steps st
        WHERE st.version_id = v.id AND st.round = v.submit_round AND st.status = 'WAITING' AND v.status = 'IN_REVIEW'
          AND v.author_account_id <> @account_id::text
          AND (st.approver_permission = ANY(@held_keys::text[])
               OR (st.due_at <= now() AND st.escalation_permission = ANY(@held_keys::text[])))
          AND NOT EXISTS (
              SELECT 1 FROM privacy_notice_steps e
              WHERE e.version_id = st.version_id AND e.round = st.round AND e.step_order < st.step_order AND e.status = 'WAITING')))
ORDER BY v.created_at DESC, v.id DESC
LIMIT @page_size OFFSET @page_offset;

-- name: CountVersions :one
SELECT count(*)
FROM privacy_notice_versions v
WHERE NOT EXISTS (
        SELECT 1 FROM privacy_notice_version_companies c
        WHERE c.version_id = v.id AND NOT (@scope_all::boolean OR c.company_id = ANY(@scope_company_ids::text[])))
  AND (@scope_all::boolean OR EXISTS (SELECT 1 FROM privacy_notice_version_companies a WHERE a.version_id = v.id))
  AND (sqlc.narg(status)::privacy_notice_status IS NULL OR v.status = sqlc.narg(status)::privacy_notice_status)
  AND (sqlc.narg(company_id)::text IS NULL OR EXISTS (
        SELECT 1 FROM privacy_notice_version_companies c WHERE c.version_id = v.id AND c.company_id = sqlc.narg(company_id)::text))
  AND (sqlc.narg(search)::text IS NULL OR v.title ILIKE '%' || sqlc.narg(search)::text || '%')
  AND (NOT @waiting_only::boolean OR EXISTS (
        SELECT 1 FROM privacy_notice_steps st
        WHERE st.version_id = v.id AND st.round = v.submit_round AND st.status = 'WAITING' AND v.status = 'IN_REVIEW'
          AND v.author_account_id <> @account_id::text
          AND (st.approver_permission = ANY(@held_keys::text[])
               OR (st.due_at <= now() AND st.escalation_permission = ANY(@held_keys::text[])))
          AND NOT EXISTS (
              SELECT 1 FROM privacy_notice_steps e
              WHERE e.version_id = st.version_id AND e.round = st.round AND e.step_order < st.step_order AND e.status = 'WAITING')));

-- name: CountWaitingForAccount :one
-- The `counts.waiting_me` of the list: the versions of the scope whose current step the account may decide (a step
-- key it holds, or the escalation key after the due time). The author never counts (BR4).
SELECT count(*)
FROM privacy_notice_versions v
WHERE v.status = 'IN_REVIEW'
  AND v.author_account_id <> @account_id::text
  AND NOT EXISTS (
        SELECT 1 FROM privacy_notice_version_companies c
        WHERE c.version_id = v.id AND NOT (@scope_all::boolean OR c.company_id = ANY(@scope_company_ids::text[])))
  AND (@scope_all::boolean OR EXISTS (SELECT 1 FROM privacy_notice_version_companies a WHERE a.version_id = v.id))
  AND EXISTS (
        SELECT 1 FROM privacy_notice_steps st
        WHERE st.version_id = v.id AND st.round = v.submit_round AND st.status = 'WAITING'
          AND (st.approver_permission = ANY(@held_keys::text[])
               OR (st.due_at <= now() AND st.escalation_permission = ANY(@held_keys::text[])))
          AND NOT EXISTS (
              SELECT 1 FROM privacy_notice_steps e
              WHERE e.version_id = st.version_id AND e.round = st.round AND e.step_order < st.step_order AND e.status = 'WAITING'));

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

-- Decide (T25) --------------------------------------------------------------------------------------------

-- name: ListStepsOfRound :many
SELECT step_order, approver_permission, COALESCE(escalation_permission, '')::text AS escalation_permission,
       COALESCE(time_limit_hours, 0)::int AS time_limit_hours, status, due_at
FROM privacy_notice_steps
WHERE version_id = @version_id AND round = @round
ORDER BY step_order ASC;

-- name: DecideStep :execrows
-- The conditional update of a decision (D12, BR4): the step must be WAITING, no earlier step may wait, and the
-- version must be IN_REVIEW in this round. Two parallel decisions on one step have one winner: the loser matches
-- no row. The check `decided_by <> author_account_id` is a database check as well.
UPDATE privacy_notice_steps st
SET status = @status::privacy_notice_step_status, decided_by = @actor_account_id, decided_at = now(), updated_at = now()
WHERE st.version_id = @version_id AND st.round = @round AND st.step_order = @step_order AND st.status = 'WAITING'
  AND NOT EXISTS (
      SELECT 1 FROM privacy_notice_steps e
      WHERE e.version_id = st.version_id AND e.round = st.round AND e.step_order < st.step_order AND e.status = 'WAITING')
  AND EXISTS (
      SELECT 1 FROM privacy_notice_versions v
      WHERE v.id = st.version_id AND v.status = 'IN_REVIEW' AND v.submit_round = st.round);

-- name: SkipLaterSteps :exec
-- A reject ends the round: every later WAITING step is skipped (BR4).
UPDATE privacy_notice_steps
SET status = 'SKIPPED', updated_at = now()
WHERE version_id = @version_id AND round = @round AND step_order > @step_order AND status = 'WAITING';

-- name: StartStep :one
-- The step becomes current: its time limit starts now. A step with no limit has no due time.
UPDATE privacy_notice_steps
SET due_at = CASE WHEN time_limit_hours > 0 THEN now() + make_interval(hours => time_limit_hours) END, updated_at = now()
WHERE version_id = @version_id AND round = @round AND step_order = @step_order AND status = 'WAITING'
RETURNING due_at;

-- name: InsertDecision :exec
-- BR22: one append-only row per decided step. The unique key (version, round, step) allows one decision.
INSERT INTO privacy_notice_decisions (version_id, round, step_order, actor_account_id, decision, reason)
VALUES (@version_id, @round, @step_order, @actor_account_id, @decision::privacy_notice_decision_kind, sqlc.narg(reason)::text);

-- name: TakePublishLock :exec
-- BR13: the final approval takes the publish lock exclusive (namespace 7_308_005 of the registry; second key 0) before
-- it publishes, and holds it until the commit. An acknowledgement takes it shared, so the two are ordered.
SELECT pg_advisory_xact_lock(@namespace::int, 0);

-- name: PublishVersion :one
-- BR7: the final approval. It matches only an IN_REVIEW version, so a second publish matches no row.
UPDATE privacy_notice_versions
SET status = 'PUBLISHED', published_at = now(), updated_at = now()
WHERE id = @id AND status = 'IN_REVIEW'
RETURNING published_at;

-- name: ReturnVersionToDraft :execrows
-- BR4: a reject returns the version to DRAFT. The number and the hash stay; the next submit sets them again.
UPDATE privacy_notice_versions
SET status = 'DRAFT', updated_at = now()
WHERE id = @id AND status = 'IN_REVIEW';

-- Detail and list figures (T26) ---------------------------------------------------------------------------

-- name: ListStepsForDetail :many
-- The steps of one round with the name of the account that decided. The name is empty when the account is gone.
SELECT st.round, st.step_order, st.approver_permission, COALESCE(st.escalation_permission, '')::text AS escalation_permission,
       st.status, st.due_at, st.decided_at, a.id AS decided_by_id,
       COALESCE(NULLIF(btrim(u.first_name || ' ' || COALESCE(u.last_name, '')), ''), a.email, '')::text AS decided_by_name
FROM privacy_notice_steps st
LEFT JOIN accounts a ON a.id = st.decided_by
LEFT JOIN users u ON u.account_id = a.id
WHERE st.version_id = @version_id AND st.round = @round
ORDER BY st.step_order ASC;

-- name: ListDecisionHistory :many
-- BR22: every decision of every round, oldest first.
SELECT d.round, d.step_order, d.decision, d.reason, d.decided_at, a.id AS actor_id,
       COALESCE(NULLIF(btrim(u.first_name || ' ' || COALESCE(u.last_name, '')), ''), a.email, '')::text AS actor_name
FROM privacy_notice_decisions d
LEFT JOIN accounts a ON a.id = d.actor_account_id
LEFT JOIN users u ON u.account_id = a.id
WHERE d.version_id = @version_id
ORDER BY d.round ASC, d.step_order ASC;

-- name: ListCurrentStepNumbers :many
-- The current step of each IN_REVIEW version of the page: the first WAITING step of the current round.
SELECT st.version_id, min(st.step_order)::int AS step_order
FROM privacy_notice_steps st
JOIN privacy_notice_versions v ON v.id = st.version_id AND v.submit_round = st.round AND v.status = 'IN_REVIEW'
WHERE st.version_id = ANY(@version_ids::text[]) AND st.status = 'WAITING'
GROUP BY st.version_id;

-- name: ListAckCounts :many
SELECT version_id, count(*)::int AS ack_count
FROM privacy_notice_acknowledgements
WHERE version_id = ANY(@version_ids::text[])
GROUP BY version_id;

-- name: ListAudienceSummaries :many
-- The audience of a PUBLISHED version (README A1): the ACTIVE employees of its companies and, when it lists employee
-- types, those whose effective assignment on the date has one of them (the rule of the reader, BR9). One statement
-- for the whole page. `acknowledged_count` counts the audience members that acknowledged this version.
WITH aud AS (
    SELECT v.id AS version_id, e.id AS employee_id
    FROM privacy_notice_versions v
    JOIN privacy_notice_version_companies c ON c.version_id = v.id
    JOIN employees e ON e.company_id = c.company_id AND e.status = 'ACTIVE'
    WHERE v.id = ANY(@version_ids::text[]) AND v.status = 'PUBLISHED'
      AND (NOT EXISTS (SELECT 1 FROM privacy_notice_version_employee_types t WHERE t.version_id = v.id)
           OR EXISTS (
               SELECT 1 FROM privacy_notice_version_employee_types t
               WHERE t.version_id = v.id AND t.employee_type_id = (
                   SELECT a.employee_type_id FROM employee_assignments a
                   WHERE a.employee_id = e.id AND a.cancelled_at IS NULL AND a.period @> @business_date::date
                   ORDER BY a.priority DESC, lower(a.period) DESC
                   LIMIT 1)))
)
SELECT aud.version_id, count(*)::int AS audience_count,
       (count(*) FILTER (WHERE EXISTS (
            SELECT 1 FROM privacy_notice_acknowledgements k
            WHERE k.version_id = aud.version_id AND k.employee_id = aud.employee_id)))::int AS acknowledged_count
FROM aud
GROUP BY aud.version_id;

-- Jobs (T28) ----------------------------------------------------------------------------------------------

-- name: ListAudienceAccountChunk :many
-- One keyset chunk of the audience of a PUBLISHED version (the rule of ListAudienceSummaries), ordered by employee
-- id. The caller passes the last employee id of the previous chunk ('' for the first) and the chunk size (D09).
SELECT e.id AS employee_id, e.account_id
FROM privacy_notice_versions v
JOIN privacy_notice_version_companies c ON c.version_id = v.id
JOIN employees e ON e.company_id = c.company_id AND e.status = 'ACTIVE'
WHERE v.id = @version_id AND v.status = 'PUBLISHED' AND e.id > @after_employee_id::text
  AND (NOT EXISTS (SELECT 1 FROM privacy_notice_version_employee_types t WHERE t.version_id = v.id)
       OR EXISTS (
           SELECT 1 FROM privacy_notice_version_employee_types t
           WHERE t.version_id = v.id AND t.employee_type_id = (
               SELECT a.employee_type_id FROM employee_assignments a
               WHERE a.employee_id = e.id AND a.cancelled_at IS NULL AND a.period @> @business_date::date
               ORDER BY a.priority DESC, lower(a.period) DESC
               LIMIT 1)))
ORDER BY e.id ASC
LIMIT @chunk_size::int;

-- name: InsertNoticesReturningNew :many
-- BR16, AC27: the dedupe rows of one chunk. Only an account without a row comes back, so a rerun of the job or a
-- retry of a chunk notifies nobody twice.
INSERT INTO privacy_notice_notices (version_id, account_id)
SELECT @version_id::text, a FROM unnest(@account_ids::text[]) AS a
ON CONFLICT (version_id, account_id) DO NOTHING
RETURNING account_id;

-- name: EscalateStep :one
-- BR17, AC28: marks the step escalated with one conditional update (D12). It matches only a WAITING, past-due,
-- not yet escalated step of the current round, with a version that is IN_REVIEW and no earlier WAITING step.
-- Two runs have one winner: the loser matches no row.
UPDATE privacy_notice_steps st
SET escalated_at = now(), updated_at = now()
WHERE st.version_id = @version_id AND st.round = @round AND st.step_order = @step_order
  AND st.status = 'WAITING' AND st.escalated_at IS NULL AND st.escalation_permission IS NOT NULL
  AND st.due_at IS NOT NULL AND st.due_at <= now()
  AND NOT EXISTS (
      SELECT 1 FROM privacy_notice_steps e
      WHERE e.version_id = st.version_id AND e.round = st.round AND e.step_order < st.step_order AND e.status = 'WAITING')
  AND EXISTS (
      SELECT 1 FROM privacy_notice_versions v
      WHERE v.id = st.version_id AND v.status = 'IN_REVIEW' AND v.submit_round = st.round)
RETURNING st.escalation_permission;
