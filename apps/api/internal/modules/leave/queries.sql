-- Leave store queries (docs/modules/leave/data.md → Queries; plan T32). This file replaces the placeholder of T79.
-- Later tasks of the track append their queries here: the ledger service (T83, T33, T34), the jobs (T35, T36),
-- the types (T37), the reads (T39), and the import (T82).
-- Units are half days (BR2). A lot has "units left" equal to the sum of its entries: the creating entry (GRANT,
-- COMP_CREDIT, CARRY in, ADJUST, OPENING) is positive, and USE, EXPIRE, and a negative ADJUST or CARRY out are negative.

-- The employee lock (D12). Every function that writes entries of one employee takes it first, in the transaction of the
-- write. The namespace 7_312_001 is "leave employee ledger" in the registry of
-- .agents/skills/backend-database/references/queries.md → Lock namespace registry.
-- name: LockEmployeeLedger :exec
SELECT pg_advisory_xact_lock(7312001, hashtext(@employee_id::text));

-- Locks several employees in one statement. The lock key is hashtext(id), and two ids can share a hash. So the statement
-- computes each hash once, keeps the distinct values, and takes the locks in ascending hash order (D14). Two chunks
-- [A, B] and [B, C] with hash(A) = hash(C) then take the same keys in the same order and never deadlock.
-- An import chunk uses it, so two uploads A-B and B-A never wait for each other.
-- name: LockEmployeesLedger :exec
SELECT pg_advisory_xact_lock(7312001, ordered.key)
FROM (SELECT k.key FROM (SELECT DISTINCT hashtext(t.id) AS key FROM unnest(@employee_ids::text[]) AS t(id)) AS k ORDER BY k.key) AS ordered;

-- The head is created on first use, then read under the employee lock.
-- name: EnsureHead :exec
INSERT INTO leave_balance_heads (employee_id, bucket)
VALUES (@employee_id, @bucket)
ON CONFLICT (employee_id, bucket) DO NOTHING;

-- name: GetHeadForUpdate :one
SELECT employee_id, bucket, balance_units, held_units
FROM leave_balance_heads
WHERE employee_id = @employee_id AND bucket = @bucket
FOR UPDATE;

-- The delta of one entry, applied in the same transaction as the entry. The CHECKs of the head are the second guard
-- of "held <= balance" and "balance >= 0" (BR7, D03).
-- name: ApplyHead :one
UPDATE leave_balance_heads
SET balance_units = balance_units + @balance_delta::int,
    held_units = held_units + @held_delta::int
WHERE employee_id = @employee_id AND bucket = @bucket
RETURNING employee_id, bucket, balance_units, held_units;

-- name: ListHeads :many
SELECT employee_id, bucket, balance_units, held_units
FROM leave_balance_heads
WHERE employee_id = @employee_id
ORDER BY bucket;

-- Test and audit read: the ledger summed from zero, to compare with the head (AC26).
-- name: ReplayBalance :many
SELECT bucket,
       COALESCE(SUM(balance_units), 0)::int AS balance_units,
       COALESCE(SUM(held_units), 0)::int AS held_units
FROM leave_ledger_entries
WHERE employee_id = @employee_id
GROUP BY bucket
ORDER BY bucket;

-- Lots with units left, first-expiring-first (BR6). held_in_lot is the sum of held units of the entries of the lot
-- (data rule 3). A lot past its expires_on is listed too: the caller filters by the business date where it matters.
-- name: ListOpenLots :many
SELECT l.id, l.employee_id, l.bucket, l.source, l.granted_units, l.period_start, l.period_end, l.expires_on, l.period_no,
       e.units_left::int AS units_left,
       e.held_in_lot::int AS held_in_lot
FROM leave_lots l
JOIN LATERAL (
    SELECT COALESCE(SUM(x.balance_units), 0) AS units_left, COALESCE(SUM(x.held_units), 0) AS held_in_lot
    FROM leave_ledger_entries x
    WHERE x.lot_id = l.id AND x.employee_id = l.employee_id AND x.bucket = l.bucket
) e ON true
WHERE l.employee_id = @employee_id AND l.bucket = @bucket AND e.units_left > 0
ORDER BY l.expires_on, l.id;

-- The usable units for a new hold on a business date (data rule 3a). A lot is usable when expires_on is after the
-- date. The value is net of held units, so the caller compares it with the requested units and subtracts nothing.
-- name: UsableBalance :one
SELECT COALESCE(SUM(e.units_left - e.held_in_lot), 0)::int AS usable_units
FROM leave_lots l
JOIN LATERAL (
    SELECT COALESCE(SUM(x.balance_units), 0) AS units_left, COALESCE(SUM(x.held_units), 0) AS held_in_lot
    FROM leave_ledger_entries x
    WHERE x.lot_id = l.id AND x.employee_id = l.employee_id AND x.bucket = l.bucket
) e ON true
WHERE l.employee_id = @employee_id AND l.bucket = @bucket AND l.expires_on > @as_of::date AND e.units_left > 0;

-- The balance, the held units, and the usable units of both buckets in one statement, so that all three numbers come
-- from one snapshot (data rule 3a). A bucket with no head has zeros. usable_units is net of held units, as UsableBalance.
-- name: BalanceSnapshot :many
SELECT b.bucket::text AS bucket,
       COALESCE(h.balance_units, 0)::int AS balance_units,
       COALESCE(h.held_units, 0)::int AS held_units,
       (SELECT COALESCE(SUM(e.units_left - e.held_in_lot), 0)
        FROM leave_lots l
        JOIN LATERAL (
            SELECT COALESCE(SUM(x.balance_units), 0) AS units_left, COALESCE(SUM(x.held_units), 0) AS held_in_lot
            FROM leave_ledger_entries x
            WHERE x.lot_id = l.id AND x.employee_id = l.employee_id AND x.bucket = l.bucket
        ) e ON true
        WHERE l.employee_id = @employee_id AND l.bucket = b.bucket AND l.expires_on > @as_of::date AND e.units_left > 0
       )::int AS usable_units
FROM (VALUES ('ANNUAL'), ('COMPENSATORY')) AS b(bucket)
LEFT JOIN leave_balance_heads h ON h.employee_id = @employee_id AND h.bucket = b.bucket
ORDER BY b.bucket;

-- name: InsertLot :one
INSERT INTO leave_lots (employee_id, bucket, source, granted_units, period_start, period_end, expires_on, period_no)
VALUES (@employee_id, @bucket, @source, @granted_units, sqlc.narg('period_start'), sqlc.narg('period_end'), @expires_on, sqlc.narg('period_no'))
RETURNING id, employee_id, bucket, source, granted_units, period_start, period_end, expires_on, period_no, created_at;

-- Replay check under the lock: the operation by its unique key (BR7, S11).
-- name: GetOperation :one
SELECT id, operation_kind, employee_id, reference_type, reference_id, request_hash, actor_account_id, as_of, adjustment_run_id, created_at
FROM leave_operations
WHERE reference_type = @reference_type AND reference_id = @reference_id AND operation_kind = @operation_kind;

-- The entries of one operation as stored, for a replay. The order is stable: time, then id.
-- name: ListOperationEntries :many
SELECT id, employee_id, lot_id, operation_id, bucket, kind, balance_units, held_units, reference_type, reference_id,
       reference_date, occurred_on, actor_account_id, reason, transfer_id, created_at
FROM leave_ledger_entries
WHERE operation_id = @operation_id AND employee_id = @employee_id
ORDER BY created_at, id;

-- The entries of one kind that name one reference (for example the HOLD entries of a request, or the USE entries of the
-- approved source request). The caller sorts by lot where the order matters.
-- name: ListEntriesByReference :many
SELECT id, employee_id, lot_id, operation_id, bucket, kind, balance_units, held_units, reference_type, reference_id,
       reference_date, occurred_on, actor_account_id, reason, transfer_id, created_at
FROM leave_ledger_entries
WHERE employee_id = @employee_id AND reference_type = @reference_type AND reference_id = @reference_id AND kind = @kind
ORDER BY created_at, id;

-- The expiry date of the lot of one entry, for the ordering of a USE (first-expiring-first, BR6).
-- name: GetLot :one
SELECT id, employee_id, bucket, source, granted_units, period_start, period_end, expires_on, period_no, created_at
FROM leave_lots
WHERE id = @id;

-- One leave type with its item. The caller decides what an inactive item means.
-- name: GetLeaveType :one
SELECT i.id, i.code, i.name, i.active, i.sort_order, t.deducts, t.paid, t.document_rule, t.count_basis, t.allows_half_day,
       t.excuses_attendance, t.eligible_gender
FROM reference_list_items i
JOIN leave_types t ON t.item_id = i.id
WHERE i.kind = 'leave_type' AND i.id = @id;

-- The active types for the request form, in list order.
-- name: ListActiveLeaveTypes :many
SELECT i.id, i.code, i.name, i.active, i.sort_order, t.deducts, t.paid, t.document_rule, t.count_basis, t.allows_half_day,
       t.excuses_attendance, t.eligible_gender
FROM reference_list_items i
JOIN leave_types t ON t.item_id = i.id
WHERE i.kind = 'leave_type' AND i.active
ORDER BY i.sort_order, i.name, i.id;

-- The gender of the subject employee. An empty text means that the employee has no gender (BR gender rule).
-- name: GetEmployeeGender :one
SELECT COALESCE(gender::text, '')::text AS gender
FROM employees
WHERE id = @id;

-- The unique key of the operation is the second guard against a lost lock (D03): the service maps 23505.
-- name: InsertOperation :one
INSERT INTO leave_operations (operation_kind, employee_id, reference_type, reference_id, request_hash, actor_account_id, as_of, adjustment_run_id)
VALUES (@operation_kind, @employee_id, @reference_type, @reference_id, sqlc.narg('request_hash'), sqlc.narg('actor_account_id'), @as_of, sqlc.narg('adjustment_run_id'))
RETURNING id, operation_kind, employee_id, reference_type, reference_id, request_hash, actor_account_id, as_of, adjustment_run_id, created_at;

-- name: InsertEntry :one
INSERT INTO leave_ledger_entries (employee_id, lot_id, operation_id, bucket, kind, balance_units, held_units,
                                  reference_type, reference_id, reference_date, occurred_on, actor_account_id, reason, transfer_id)
VALUES (@employee_id, @lot_id, @operation_id, @bucket, @kind, @balance_units, @held_units,
        @reference_type, @reference_id, sqlc.narg('reference_date'), @occurred_on, sqlc.narg('actor_account_id'), sqlc.narg('reason'), sqlc.narg('transfer_id'))
RETURNING id, employee_id, lot_id, operation_id, bucket, kind, balance_units, held_units, reference_type, reference_id,
          reference_date, occurred_on, actor_account_id, reason, transfer_id, created_at;

-- Many entries of one operation in one statement (D09). The shared columns are one value each. The rows come in the order
-- of the arrays, so the entries keep the order of the plan.
-- name: InsertEntries :many
INSERT INTO leave_ledger_entries (employee_id, lot_id, operation_id, bucket, kind, balance_units, held_units,
                                  reference_type, reference_id, reference_date, occurred_on, actor_account_id, reason)
SELECT @employee_id::text, r.lot_id, @operation_id::text, r.bucket, r.kind, r.balance_units, r.held_units,
       @reference_type::text, @reference_id::text, r.reference_date, @occurred_on::date, sqlc.narg('actor_account_id')::text, sqlc.narg('reason')::text
FROM (
    SELECT a.lot_id, b.bucket, k.kind, bu.balance_units, hu.held_units, rd.reference_date, a.ord
    FROM unnest(@lot_ids::text[]) WITH ORDINALITY AS a(lot_id, ord)
    JOIN unnest(@buckets::text[]) WITH ORDINALITY AS b(bucket, ord) ON b.ord = a.ord
    JOIN unnest(@kinds::text[]) WITH ORDINALITY AS k(kind, ord) ON k.ord = a.ord
    JOIN unnest(@balance_units::int[]) WITH ORDINALITY AS bu(balance_units, ord) ON bu.ord = a.ord
    JOIN unnest(@held_units::int[]) WITH ORDINALITY AS hu(held_units, ord) ON hu.ord = a.ord
    JOIN unnest(@reference_dates::date[]) WITH ORDINALITY AS rd(reference_date, ord) ON rd.ord = a.ord
) AS r
ORDER BY r.ord
RETURNING id, employee_id, lot_id, operation_id, bucket, kind, balance_units, held_units, reference_type, reference_id,
          reference_date, occurred_on, actor_account_id, reason, transfer_id, created_at;

-- The HOLD entries of a request summed per lot, first-expiring-first, in one query (D09, data rule 3).
-- name: ListHeldLots :many
SELECT e.lot_id, e.bucket, SUM(e.held_units)::int AS held_units, l.expires_on
FROM leave_ledger_entries e
JOIN leave_lots l ON l.id = e.lot_id
WHERE e.employee_id = @employee_id AND e.reference_type = 'REQUEST' AND e.reference_id = @reference_id AND e.kind = 'HOLD'
GROUP BY e.lot_id, e.bucket, l.expires_on
ORDER BY l.expires_on, e.lot_id;

-- The join date of the employee, the anchor of the first period (flow.md → Lot dates and the chain).
-- name: GetEmployeeJoinDate :one
SELECT join_date
FROM employees
WHERE id = @id;

-- The employee of an account, for the self-adjust refusal (BR15). No row means that the account has no employee.
-- name: GetEmployeeIDByAccount :one
SELECT id
FROM employees
WHERE account_id = @account_id;

-- The next due date of the latest grant mark of an employee. No row means that the grant job has not marked the employee.
-- name: GetLatestGrantNextDue :one
SELECT next_due_on
FROM leave_grant_marks
WHERE employee_id = @employee_id
ORDER BY period_start DESC
LIMIT 1;

-- One adjustment operation adds 1 to the counter of the actor and the business date in one atomic upsert (BR18, D03).
-- The first operation that makes the count pass the threshold sets alerted_at. Nothing is refused.
-- name: BumpAdjustCounter :one
INSERT INTO leave_adjust_counters (actor_account_id, day, count)
VALUES (@actor_account_id, @day, 1)
ON CONFLICT (actor_account_id, day) DO UPDATE
SET count = leave_adjust_counters.count + 1,
    alerted_at = CASE
        WHEN leave_adjust_counters.count + 1 > @threshold::int AND leave_adjust_counters.alerted_at IS NULL THEN now()
        ELSE leave_adjust_counters.alerted_at
    END
RETURNING count, alerted_at;

-- The fixed go-live date of the grant job (data.md → leave_cursors). The job never grants a period that starts before it.
-- No row means that the post-sync seed of cmd/migrate has not run (plan T68).
-- name: GetGrantFrom :one
SELECT grant_from
FROM leave_cursors
WHERE name = 'annual_grant';

-- The active employees whose latest grant mark is due, and the active employees that have no mark (they get an opening
-- mark first). Eligibility is not a filter: an ineligible or zero-grant period is selected too, so that the settle step
-- writes its mark (BR3, AC3, AC29). Keyset on the employee id, so a failed employee never blocks a later one (J03).
-- name: DueAnniversaries :many
WITH latest AS (
    SELECT DISTINCT ON (m.employee_id) m.employee_id, m.next_due_on
    FROM leave_grant_marks m
    WHERE m.employee_id > @after::text
    ORDER BY m.employee_id, m.period_start DESC
)
SELECT e.id
FROM employees e
LEFT JOIN latest l ON l.employee_id = e.id
WHERE e.status = 'ACTIVE' AND e.id > @after::text AND (l.employee_id IS NULL OR l.next_due_on <= @today::date)
ORDER BY e.id
LIMIT @take::int;

-- Whether the employee is ACTIVE now, read under the employee lock by the grant job. The batch selected the employee
-- before the lock, so the status can have changed since (BR3). FOR SHARE makes a status change that is still open commit
-- first, and a later change wait until the grant transaction ends (D03, s6-F1).
-- name: IsEmployeeActive :one
SELECT (status = 'ACTIVE')::boolean AS active
FROM employees
WHERE id = @id
FOR SHARE;

-- The latest mark of one employee, read under the employee lock. No row means that the employee has no mark yet.
-- name: GetLatestGrantMark :one
SELECT period_start, period_no, period_months, next_due_on
FROM leave_grant_marks
WHERE employee_id = @employee_id
ORDER BY period_start DESC
LIMIT 1;

-- The units that EXPIRE entries of an employee took on a date, as a positive number. The job reads it after it writes an
-- EXPIRE entry, to raise the one lapse notification of the employee (J02).
-- name: SumExpiredOn :one
SELECT COALESCE(-SUM(balance_units), 0)::int AS expired_units
FROM leave_ledger_entries
WHERE employee_id = @employee_id AND kind = 'EXPIRE' AND occurred_on = @occurred_on::date;

-- The account of an employee, for the lapse notification. An employee with no account has no notification.
-- name: GetAccountIDByEmployee :one
SELECT account_id
FROM employees
WHERE id = @id;

-- The lots that lapsed (expires_on is today or earlier) and still have units left, by keyset (expires_on, id) after the last
-- lot of this run (J03). A fully held lot is listed too: the service skips it, and the run moves on without a second visit.
-- name: DueExpiryLots :many
SELECT l.id, l.employee_id, l.bucket, l.expires_on
FROM leave_lots l
JOIN LATERAL (
    SELECT COALESCE(SUM(x.balance_units), 0) AS units_left
    FROM leave_ledger_entries x
    WHERE x.lot_id = l.id AND x.employee_id = l.employee_id AND x.bucket = l.bucket
) e ON true
WHERE l.expires_on <= @today::date
  AND (l.expires_on, l.id) > (@after_expires_on::date, @after_id::text)
  AND e.units_left > 0
ORDER BY l.expires_on, l.id
LIMIT @take::int;

-- One lot with the sums of the expiry formula, read under the employee lock (data rule 5a). returned_units is R: the
-- REVERSAL units with occurred_on on or after expires_on. expired_units is E: the EXPIRE units as a positive magnitude.
-- name: GetLotExpiryState :one
SELECT l.id, l.employee_id, l.bucket, l.source, l.period_start, l.period_end, l.expires_on, l.created_at,
       e.units_left::int AS units_left,
       e.held_in_lot::int AS held_in_lot,
       e.returned_units::int AS returned_units,
       e.expired_units::int AS expired_units
FROM leave_lots l
JOIN LATERAL (
    SELECT COALESCE(SUM(x.balance_units), 0) AS units_left,
           COALESCE(SUM(x.held_units), 0) AS held_in_lot,
           COALESCE(SUM(x.balance_units) FILTER (WHERE x.kind = 'REVERSAL' AND x.occurred_on >= l.expires_on), 0) AS returned_units,
           COALESCE(-SUM(x.balance_units) FILTER (WHERE x.kind = 'EXPIRE'), 0) AS expired_units
    FROM leave_ledger_entries x
    WHERE x.lot_id = l.id AND x.employee_id = l.employee_id AND x.bucket = l.bucket
) e ON true
WHERE l.id = @id;

-- The carry already stored for a target period: the sum of the CARRY entries into the carry lots that start on the target
-- date (data rule 5a). It is a sum of transfers, not a run counter.
-- name: SumCarryStored :one
SELECT COALESCE(SUM(x.balance_units), 0)::int AS carried_units
FROM leave_ledger_entries x
JOIN leave_lots l ON l.id = x.lot_id AND l.employee_id = x.employee_id AND l.bucket = x.bucket
WHERE x.employee_id = @employee_id AND x.kind = 'CARRY' AND x.balance_units > 0
  AND l.source = 'CARRY' AND l.period_start = @target_start::date;

-- A mark settles one period. lot_id is null for a zero or skipped grant. The key (employee, period start) is the second
-- guard against a second grant of one period (BR3, AB9, D03).
-- name: InsertGrantMark :exec
INSERT INTO leave_grant_marks (employee_id, period_start, period_no, period_months, next_due_on, granted_units, lot_id)
VALUES (@employee_id, @period_start, @period_no, @period_months, @next_due_on, @granted_units, sqlc.narg('lot_id'));

-- The attributes row of a new type (T37). The item row exists already: the caller writes it first in the same transaction.
-- name: InsertLeaveType :exec
INSERT INTO leave_types (item_id, deducts, paid, document_rule, count_basis, allows_half_day, excuses_attendance,
                         eligible_gender, updated_at, updated_by)
VALUES (@item_id, @deducts, @paid, @document_rule, @count_basis, @allows_half_day, @excuses_attendance,
        sqlc.narg('eligible_gender'), now(), sqlc.narg('updated_by'));

-- One type with every attribute, locked for a state change or an update. It locks the item row and the attributes row, so
-- two writers of one type run one after the other (D14).
-- name: GetLeaveTypeForUpdate :one
SELECT i.id, i.code, i.name, i.active, i.sort_order, t.deducts, t.paid, t.document_rule, t.count_basis, t.allows_half_day,
       t.excuses_attendance, t.eligible_gender
FROM reference_list_items i
JOIN leave_types t ON t.item_id = i.id
WHERE i.kind = 'leave_type' AND i.id = @id
FOR UPDATE OF i, t;

-- One type with every attribute, no lock.
-- name: GetLeaveTypeFull :one
SELECT i.id, i.code, i.name, i.active, i.sort_order, t.deducts, t.paid, t.document_rule, t.count_basis, t.allows_half_day,
       t.excuses_attendance, t.eligible_gender
FROM reference_list_items i
JOIN leave_types t ON t.item_id = i.id
WHERE i.kind = 'leave_type' AND i.id = @id;

-- A page of types for the type list, in list order. active is a filter when set.
-- name: ListLeaveTypes :many
SELECT i.id, i.code, i.name, i.active, i.sort_order, t.deducts, t.paid, t.document_rule, t.count_basis, t.allows_half_day,
       t.excuses_attendance, t.eligible_gender, count(*) OVER ()::bigint AS total
FROM reference_list_items i
JOIN leave_types t ON t.item_id = i.id
WHERE i.kind = 'leave_type' AND (sqlc.narg('active')::bool IS NULL OR i.active = sqlc.narg('active')::bool)
ORDER BY i.sort_order, i.name, i.id
LIMIT @page_size OFFSET @page_offset;

-- The total of ListLeaveTypes with the same filter. The page uses it when the page has no row.
-- name: CountLeaveTypes :one
SELECT count(*)::bigint
FROM reference_list_items i
JOIN leave_types t ON t.item_id = i.id
WHERE i.kind = 'leave_type' AND (sqlc.narg('active')::bool IS NULL OR i.active = sqlc.narg('active')::bool);

-- A change of the attributes. A null argument keeps the stored value. The gender has its own flag, because a null gender
-- is a value (every gender): set_gender true writes eligible_gender, null included.
-- name: UpdateLeaveTypeAttributes :exec
UPDATE leave_types SET
    deducts = COALESCE(sqlc.narg('deducts'), deducts),
    paid = COALESCE(sqlc.narg('paid'), paid),
    document_rule = COALESCE(sqlc.narg('document_rule'), document_rule),
    count_basis = COALESCE(sqlc.narg('count_basis'), count_basis),
    allows_half_day = COALESCE(sqlc.narg('allows_half_day'), allows_half_day),
    excuses_attendance = COALESCE(sqlc.narg('excuses_attendance'), excuses_attendance),
    eligible_gender = CASE WHEN @set_gender::bool THEN sqlc.narg('eligible_gender') ELSE eligible_gender END,
    updated_at = now(),
    updated_by = sqlc.narg('updated_by')
WHERE item_id = @item_id;

-- The stored result of a command of one actor (S11).
-- name: GetCommand :one
SELECT request_hash, result_ref
FROM leave_commands
WHERE actor_account_id = @actor_account_id AND operation = @operation AND idempotency_key = @idempotency_key;

-- Claims the key. No row returned means that another transaction stored the key first (D03).
-- name: InsertCommand :one
INSERT INTO leave_commands (actor_account_id, operation, idempotency_key, request_hash, result_ref)
VALUES (@actor_account_id, @operation, @idempotency_key, @request_hash, @result_ref)
ON CONFLICT (actor_account_id, operation, idempotency_key) DO NOTHING
RETURNING id;

-- The adjustment upload preview (T38). One read for every employee number of the file (D09). The status is the
-- current status: the execute job checks the status of the business date again when it writes (BR17).
-- name: ImportAdjustEmployees :many
SELECT id, employee_number, company_id, status::text AS status
FROM employees
WHERE employee_number = ANY(@numbers::text[]);

-- The usable units of the annual bucket of many employees on a business date, as UsableBalance counts them (data rule
-- 3a). An employee with no usable lot has no row. One read for the file (D09).
-- name: ImportAdjustUsable :many
SELECT l.employee_id, COALESCE(SUM(e.units_left - e.held_in_lot), 0)::int AS usable_units
FROM leave_lots l
JOIN LATERAL (
    SELECT COALESCE(SUM(x.balance_units), 0) AS units_left, COALESCE(SUM(x.held_units), 0) AS held_in_lot
    FROM leave_ledger_entries x
    WHERE x.lot_id = l.id AND x.employee_id = l.employee_id AND x.bucket = l.bucket
) e ON true
WHERE l.employee_id = ANY(@employee_ids::text[]) AND l.bucket = 'ANNUAL' AND l.expires_on > @as_of::date AND e.units_left > 0
GROUP BY l.employee_id;

-- The adjustment upload execute (T82). The company of each employee of a chunk, so the job checks the company access
-- list of the uploader again when it writes (S05). One read for the chunk (D09).
-- name: ImportAdjustCompanies :many
SELECT id, company_id
FROM employees
WHERE id = ANY(@employee_ids::text[]);

-- The summary row of a run, created in the execute transaction (BR18). A second insert of the same import id is the
-- second guard of a double execute (AB8): the unique key refuses it.
-- name: InsertAdjustmentRun :one
INSERT INTO leave_adjustment_runs (import_id, actor_account_id, reason, updated_at)
VALUES (@import_id, @actor_account_id, @reason, @now)
RETURNING id;

-- The email of the account that uploaded the file: the job logs its activity lines under it (S02). The args hold the id only.
-- name: ImportActorEmail :one
SELECT email FROM accounts WHERE id = @id::text;

-- The id of the summary row of a run, to link each upload operation to it.
-- name: GetAdjustmentRunID :one
SELECT id
FROM leave_adjustment_runs
WHERE import_id = @import_id AND actor_account_id = @actor_account_id;

-- The job starts: QUEUED becomes ACTIVE. A retry that finds ACTIVE keeps it. A final run never moves back.
-- name: StartAdjustmentRun :execrows
UPDATE leave_adjustment_runs
SET state = 'ACTIVE', updated_at = @now
WHERE import_id = @import_id AND state IN ('QUEUED', 'ACTIVE');

-- The job ends well: the final state and the two counts, in the transaction that completes the run record.
-- name: CompleteAdjustmentRun :execrows
UPDATE leave_adjustment_runs
SET state = 'COMPLETED', applied_rows = @applied_rows, skipped_rows = @skipped_rows, updated_at = @now
WHERE import_id = @import_id AND state IN ('QUEUED', 'ACTIVE');

-- The run failed for good: the fixed code of the run record. A COMPLETED or FAILED row stays as it is.
-- name: FailAdjustmentRun :execrows
UPDATE leave_adjustment_runs
SET state = 'FAILED', error_code = @error_code, updated_at = @now
WHERE import_id = @import_id AND state IN ('QUEUED', 'ACTIVE');

-- ───────────────────────── The balance reads and the adjustment endpoint (T39) ─────────────────────────

-- The employee of a token account, for the own routes. No row means that the account has no employee (an empty balance).
-- name: GetOwnEmployee :one
SELECT id
FROM employees
WHERE account_id = @account_id;

-- One employee with the company, for the scope check of an HR read or an adjustment. The caller gives a missing row and
-- an out-of-scope row the same 404 (ADR 0035, S05).
-- name: GetEmployeeForBalance :one
SELECT id, employee_number, full_name, status::text AS status, company_id
FROM employees
WHERE id = @id;

-- The same row, with a share lock. A write that checks the company scope takes it, so the company cannot change before
-- the write commits (S05, s24-F2). It needs a read-write transaction.
-- name: GetEmployeeForBalanceShare :one
SELECT id, employee_number, full_name, status::text AS status, company_id
FROM employees
WHERE id = @id
FOR SHARE;

-- The earliest lot of an employee with free units that has not lapsed on the date, and its free units (the lapse line).
-- name: GetNextExpiry :one
SELECT l.bucket, l.expires_on, (e.units_left - e.held_in_lot)::int AS free_units
FROM leave_lots l
JOIN LATERAL (
    SELECT COALESCE(SUM(x.balance_units), 0) AS units_left, COALESCE(SUM(x.held_units), 0) AS held_in_lot
    FROM leave_ledger_entries x
    WHERE x.lot_id = l.id AND x.employee_id = l.employee_id AND x.bucket = l.bucket
) e ON true
WHERE l.employee_id = @employee_id AND l.expires_on > @as_of::date AND e.units_left - e.held_in_lot > 0
ORDER BY l.expires_on, l.id
LIMIT 1;

-- The own ledger, newest first, by keyset on (occurred_on, id) (D10). The caller asks for one row more than the limit.
-- name: ListOwnLedger :many
SELECT x.id, x.occurred_on, x.kind, x.bucket, x.balance_units, x.held_units, x.reference_type, x.reference_date, x.reason
FROM leave_ledger_entries x
WHERE x.employee_id = @employee_id
  AND (sqlc.narg('after_occurred_on')::date IS NULL OR (x.occurred_on, x.id) < (sqlc.narg('after_occurred_on')::date, sqlc.narg('after_id')::text))
ORDER BY x.occurred_on DESC, x.id DESC
LIMIT @take::int;

-- The ledger of one employee for HR, newest first, paged. The actor name is the employee name of the account, then the
-- email; a system entry has none.
-- name: ListEmployeeLedger :many
SELECT x.id, x.occurred_on, x.kind, x.bucket, x.balance_units, x.held_units, x.reference_type, x.reference_date, x.reason,
       ae.full_name AS actor_employee_name, ac.email AS actor_email, count(*) OVER ()::bigint AS total
FROM leave_ledger_entries x
LEFT JOIN accounts ac ON ac.id = x.actor_account_id
LEFT JOIN employees ae ON ae.account_id = x.actor_account_id
WHERE x.employee_id = @employee_id
ORDER BY x.occurred_on DESC, x.id DESC
LIMIT @page_size OFFSET @page_offset;

-- The number of entries of one employee. The page uses it when the page has no row, so the total stays right.
-- name: CountEmployeeLedger :one
SELECT count(*)::bigint
FROM leave_ledger_entries
WHERE employee_id = @employee_id;

-- The entries of one adjustment, by id, in a stable order. The adjustment response reads them after the write.
-- name: ListLedgerEntriesByIDs :many
SELECT x.id, x.occurred_on, x.kind, x.bucket, x.balance_units, x.held_units, x.reference_type, x.reference_date, x.reason,
       ae.full_name AS actor_employee_name, ac.email AS actor_email
FROM leave_ledger_entries x
LEFT JOIN accounts ac ON ac.id = x.actor_account_id
LEFT JOIN employees ae ON ae.account_id = x.actor_account_id
WHERE x.employee_id = @employee_id AND x.id = ANY(@ids::text[])
ORDER BY x.created_at, x.id;

-- The HR list: one row per employee inside the scope, the heads pivoted, the next lapse date, one page. The sort keys are
-- fixed CASE branches (D05) and the employee id breaks every tie. The division is the primary assignment in force today.
-- name: ListBalanceRows :many
SELECT e.id AS employee_id, e.employee_number, e.full_name, e.status::text AS status,
       COALESCE(h.annual_units, 0)::int AS annual_units, COALESCE(h.comp_units, 0)::int AS comp_units,
       COALESCE(h.held_units, 0)::int AS held_units, nx.expires_on AS next_expiry_on,
       count(*) OVER ()::bigint AS total
FROM employees e
LEFT JOIN LATERAL (
    SELECT SUM(b.balance_units) FILTER (WHERE b.bucket = 'ANNUAL') AS annual_units,
           SUM(b.balance_units) FILTER (WHERE b.bucket = 'COMPENSATORY') AS comp_units,
           SUM(b.held_units) AS held_units
    FROM leave_balance_heads b
    WHERE b.employee_id = e.id
) h ON true
LEFT JOIN LATERAL (
    SELECT MIN(l.expires_on)::date AS expires_on
    FROM leave_lots l
    WHERE l.employee_id = e.id AND l.expires_on > @today::date
      -- BR4: a lot with all its units held has no free unit, so it gives no lapse date (as GetNextExpiry).
      AND (SELECT COALESCE(SUM(x.balance_units - x.held_units), 0) FROM leave_ledger_entries x
           WHERE x.lot_id = l.id AND x.employee_id = l.employee_id AND x.bucket = l.bucket) > 0
) nx ON true
WHERE e.status <> 'CANCELLED'
  AND (@scope_all::bool OR e.company_id = ANY(@company_ids::text[]))
  AND (sqlc.narg('company_id')::text IS NULL OR e.company_id = sqlc.narg('company_id')::text)
  AND (sqlc.narg('status')::text IS NULL OR e.status::text = sqlc.narg('status')::text)
  AND (sqlc.narg('pattern')::text IS NULL OR e.full_name ILIKE '%' || sqlc.narg('pattern')::text || '%'
       OR e.employee_number ILIKE '%' || sqlc.narg('pattern')::text || '%')
  AND (sqlc.narg('division_id')::text IS NULL OR EXISTS (
        SELECT 1
        FROM employee_assignments pa
        JOIN reference_list_items t ON t.kind = pa.assignment_type_kind AND t.id = pa.assignment_type_id
        WHERE pa.employee_id = e.id AND pa.cancelled_at IS NULL AND t.code = @type_code::text
          AND pa.period @> @today::date AND pa.division_id = sqlc.narg('division_id')::text))
ORDER BY
    CASE WHEN @sort_by::text = 'employee_number' AND @sort_order::text = 'asc' THEN e.employee_number END ASC,
    CASE WHEN @sort_by::text = 'employee_number' AND @sort_order::text = 'desc' THEN e.employee_number END DESC,
    CASE WHEN @sort_by::text = 'employee_name' AND @sort_order::text = 'asc' THEN e.full_name END ASC,
    CASE WHEN @sort_by::text = 'employee_name' AND @sort_order::text = 'desc' THEN e.full_name END DESC,
    CASE WHEN @sort_by::text = 'annual_units' AND @sort_order::text = 'asc' THEN COALESCE(h.annual_units, 0) END ASC,
    CASE WHEN @sort_by::text = 'annual_units' AND @sort_order::text = 'desc' THEN COALESCE(h.annual_units, 0) END DESC,
    e.id
LIMIT @page_size OFFSET @page_offset;

-- The total of ListBalanceRows with the same filter and scope. The page uses it when the page has no row.
-- name: CountBalanceRows :one
SELECT count(*)::bigint
FROM employees e
WHERE e.status <> 'CANCELLED'
  AND (@scope_all::bool OR e.company_id = ANY(@company_ids::text[]))
  AND (sqlc.narg('company_id')::text IS NULL OR e.company_id = sqlc.narg('company_id')::text)
  AND (sqlc.narg('status')::text IS NULL OR e.status::text = sqlc.narg('status')::text)
  AND (sqlc.narg('pattern')::text IS NULL OR e.full_name ILIKE '%' || sqlc.narg('pattern')::text || '%'
       OR e.employee_number ILIKE '%' || sqlc.narg('pattern')::text || '%')
  AND (sqlc.narg('division_id')::text IS NULL OR EXISTS (
        SELECT 1
        FROM employee_assignments pa
        JOIN reference_list_items t ON t.kind = pa.assignment_type_kind AND t.id = pa.assignment_type_id
        WHERE pa.employee_id = e.id AND pa.cancelled_at IS NULL AND t.code = @type_code::text
          AND pa.period @> @today::date AND pa.division_id = sqlc.narg('division_id')::text));

-- The picker of the balance filter: id, number, and name inside the scope. The caller escapes the search pattern.
-- name: LookupBalanceEmployees :many
SELECT e.id, e.employee_number, e.full_name
FROM employees e
WHERE e.status <> 'CANCELLED'
  AND (@scope_all::bool OR e.company_id = ANY(@company_ids::text[]))
  AND (sqlc.narg('pattern')::text IS NULL OR e.full_name ILIKE '%' || sqlc.narg('pattern')::text || '%'
       OR e.employee_number ILIKE '%' || sqlc.narg('pattern')::text || '%')
ORDER BY e.full_name, e.id
LIMIT @take::int;

-- ───────────────────────── The adjustment upload history (T40) ─────────────────────────

-- One page of the upload history of one account, newest first. Every role sees only its own rows (BR18). The summary row
-- outlives the run record, so the state stays after the cleanup job. The actor name is the employee name of the account,
-- then the email.
-- name: ListAdjustmentRuns :many
SELECT r.import_id, r.state, r.error_code, r.reason, r.applied_rows, r.skipped_rows, r.created_at,
       ae.full_name AS actor_employee_name, ac.email AS actor_email, count(*) OVER ()::bigint AS total
FROM leave_adjustment_runs r
JOIN accounts ac ON ac.id = r.actor_account_id
LEFT JOIN employees ae ON ae.account_id = r.actor_account_id
WHERE r.actor_account_id = @actor_account_id
ORDER BY r.created_at DESC, r.id DESC
LIMIT @page_size OFFSET @page_offset;

-- The number of upload runs of one account. The page uses it when the page has no row.
-- name: CountAdjustmentRuns :one
SELECT count(*)::bigint
FROM leave_adjustment_runs r
JOIN accounts ac ON ac.id = r.actor_account_id
WHERE r.actor_account_id = @actor_account_id;

-- The period starts of one employee that match a list of dates. The grant marks hold every real period start and next
-- start of the employee. The expiry job uses it to find the start of a legacy adjustment lot that has no period dates,
-- where month subtraction from expires_on gives more than one date (s0-F2).
-- name: ListKnownPeriodStarts :many
SELECT m.period_start AS known_start
FROM leave_grant_marks m
WHERE m.employee_id = @employee_id AND m.period_start = ANY(@candidates::date[])
UNION
SELECT m.next_due_on AS known_start
FROM leave_grant_marks m
WHERE m.employee_id = @employee_id AND m.next_due_on = ANY(@candidates::date[])
ORDER BY known_start;
