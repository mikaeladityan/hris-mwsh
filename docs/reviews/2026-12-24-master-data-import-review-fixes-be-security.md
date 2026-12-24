# Security review: Data Master import review fixes (be)

Branch: `bugfix/master-data-import-review-fixes`. Plan: `docs/plans/2026-12-24-master-data-import-review-fixes.md` (T1 to T7). Reviewed range: `origin/staging` (`6c0943cb`)`..HEAD` for `apps/api/internal/modules/{settings,organization,rbac}`.
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/modules/settings, apps/api/internal/modules/organization, apps/api/internal/modules/rbac
Skill: backend-security-review
Findings: no must-fix and no should-fix finding; 2 observations (O1, O2), none a security defect
Remediation: none needed. O1 and O2 change no code in this launch.
Re-review: first review of the track. `bun run check:security` was not run in this launch (verification is CI only, user decision 2026-12-23, temporary deviation); CI runs it on the pushed branch.
Status: PASS

## What changed

- T1 `settings/import_job.go`, `import_execute.go`, `import_write.go`: the job no longer carries a company scope in its args. Each chunk transaction reads the scope of the run owner with `rbac.ReadActAsActor` (S05, L142). A revoked `company:access:all` fails the rows of a companies chunk with `NOT_PERMITTED`. A revoked company access fails the location rows as an unknown company. `ExecuteImport` no longer reads the scope with the pool inside its transaction.
- T2 `ImportArgs` of three modules: `river:"unique"` on `ImportID` only.
- T3 payload row `new` flag; a key that was new at the preview is only inserted (`ON CONFLICT DO NOTHING`); an insert fails a row with an empty required cell.
- T4 and T5 rbac review and chunk code: pure review fixes, one `unnest` insert for positions, a sorted slug index.
- T6 the end activity line of the rbac imports has five counts.
- T7 and the new tests: test files only.

## Checklist result

### 1. Authorization and scope (S01, S05, BR26, BR53)
No route and no `RequirePerm` changed. The worker now follows the current database state of the account: the all-companies key, the access list, and an inactive account (empty scope, every row fails). In an act-as run `args.ActorID` is the account the session acts as (`importrun.ActorEmails`), the same account whose scope `ExecuteImport` read before. The reason text of a refused company row says only that the permission is gone; it holds no cell value and no other company's data.
Section result: PASS, no finding. See O1.

### 2. Integrity and races (D03, D09, J03, BR51, BR52)
- The unique key of the job is the import id alone; the status transition `Enqueue` stays the first guard.
- A key that another writer made after the preview is skipped by the atomic insert, so the job no longer overwrites a value that the other writer saved (BR51).
- Positions: one statement under `lockPositionOrder`; ranks follow the file order.
Section result: PASS, no finding.

### 3. SQL (S08, D01)
The new query `ImportInsertPositions` is in `queries.sql`, uses bound array parameters, and has no string-built SQL. `store/queries.sql.go` is sqlc output.
Section result: PASS, no finding.

### 4. Sensitive data and audit (S02, BR55)
The end line holds five counts and the list name. It holds no cell value. The failed-row issues keep the source line, the column, and a fixed code.
Section result: PASS, no finding.

### 5. Input limits and errors
No new input. The preview review of the rbac files is stricter on duplicates and keeps the same limits.
Section result: PASS, no finding.

## Observations

1. **O1, extra reads per chunk**: `rbac.ReadActAsActor` runs up to four small queries per chunk (the account, its access list, and the act-as grant tree for a non-system holder of a grant). A chunk has at most 500 rows, so the cost is small. A tighter read for the scope alone is a possible later task.
2. **O2, a run made before the fix**: a queued job of the old shape has `scope_all` in its args and rows without `new`. The decoder ignores the unknown field. Rows without the flag keep the old insert-or-update decision, and the scope is read from the database. No migration is needed.

## Coverage (owasp.md)
- Idempotency: not found: checked the execute transaction (`Enqueue`, job insert, activity line) and the unique job key.
- Race conditions: not found: checked the insert-on-conflict of new keys and the position order lock.
- N+1: not found: checked that the position chunk writes one statement and that the slug index replaces the per-row copy.
- A01 Access control / API1 / API5: not found: checked the scope read per chunk and the companies key check.
- A02 Misconfiguration, A03 Supply chain, A04 Cryptography: n/a: no config, dependency, or crypto change.
- A05 Injection: not found: checked the new query (bound parameters only).
- A06 Insecure design: not found: checked the stale-privilege window of the old job args (fixed by T1).
- A07 Authentication / API2: n/a: no token or session code changed.
- A08 Data integrity: not found: checked the payload flag and the unique key.
- A09 Logging and alerting: not found: checked the end line (counts only).
- A10 Exceptional conditions: not found: checked a missing or inactive account (rows fail) and a row with an empty required cell (the row fails, the chunk goes on).
- API3, API4, API9, API10: n/a: no route or contract change.

## Checked, no issue
- Authorization: no route changed; the worker follows the database scope.
- Integrity: atomic insert for new keys; unique job key by import id.
- Data: no cell value in a log line, an issue, or the new reason text.

## Verification run in this launch
- `go vet` of `internal/modules/settings`, `organization`, `rbac`: exit 0.
- `go build ./...` in `apps/api`: exit 0.
- `gofmt -l apps/api/internal/modules`: no output.
- Go tests that need Postgres and Redis: CI only.
