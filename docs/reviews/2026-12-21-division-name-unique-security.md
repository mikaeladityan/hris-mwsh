# Security review: division-name-unique (be-rbac)

Branch: `bugfix/division-name-unique`. Reviewed diff: `git diff 6df5f24..HEAD` (commits ff94687 and 7bb273d).
Reviewer: claude:sonnet-5-5 (Orca worker, BE position), skill `backend-security-review`.

Scope: apps/api/internal/modules/rbac, apps/api/migrations

Skill: backend-security-review

## Routes reviewed

Division routes of `apps/api/internal/modules/rbac/routes.go`: 7. The change touches only the two write paths below. The routes keep their chains.

- `POST /divisions` and `PATCH /divisions/{id}`: `RequirePerm(system.division.manage)`. Unchanged.
- `PATCH /divisions/{id}/visibility`, `DELETE /divisions/{id}/hard`: same permission. Unchanged.
- `GET /divisions`, `/tree`, `/{id}`: read permission. Unchanged.

## Change summary

- Migration 00002 adds the unique index `divisions_sibling_name_key` on `(COALESCE(parent_id, ''), lower(name))`. A DO block fails the migration and names the duplicate groups. No data changes.
- `service.go` adds `pgConstraint` and `divisionUniqueConflict`. A 23505 on `divisions_sibling_name_key` answers 409 with the BR8 message. A 23505 on `divisions_slug_key` answers 409 "Slug divisi sudah digunakan".
- `service_division.go` uses the mapper in `CreateDivision` and `UpdateDivision`. Create keeps its old answer for another 23505. Update keeps its old 500 for another 23505.

## Coverage (owasp.md)

- Idempotency: n/a. The change adds no balance, money, or document effect. A repeated create or rename ends in the same 409 at the index.
- Race conditions: found and fixed. Two writers of the same sibling name could pass the service check under READ COMMITTED. The index is now the last guard. Tests `TestSiblingNameClashWithAnUncommittedSiblingOnCreateIs409` and `...OnUpdateIs409` reproduce the race with a waiting backend and prove 409, not 500 (D13, D14, T07).
- N+1: not found. The change adds no query and no loop.
- A01 Access control / API1 / API5 / API7: not found. No route, permission key, or scope changed (S01). The 409 text carries no data of another scope.
- A02 Misconfiguration / API8: not found. No config, header, or port change.
- A03 Supply chain: n/a. No dependency change; `pgconn` was already imported by `service.go`.
- A04 Cryptography: n/a. No secret, token, or hash change.
- A05 Injection: not found. The migration SQL has no user input. The DO block builds its message with `format`. The Go change adds no SQL. Tests bind every value as a parameter, and the one regex in `division_name_test.go` is a constant.
- A06 Insecure design / API6: not found. BR8 now holds at the database (D13). Check-then-act is closed by the unique index and the 409 mapping (D03).
- A07 Authentication / API2: n/a. No auth path changed.
- A08 Data integrity: found and fixed. Sibling names are unique among all Divisions of one parent, hidden ones included. The migration refuses to run on existing duplicates, so no row is rewritten silently.
- A09 Logging and alerting: not found. The mapped 409 is an `*httpx.AppError` and carries no database text. The activity log is not changed. A mapped 409 writes no activity entry, as before for a service-check 409.
- A10 Exceptional conditions: found and fixed. A 23505 on update was an unhandled 500. The mapper returns a client error by constraint name, not by message text (E02, E03). Another 23505 keeps today's behavior.
- API3 Object properties: n/a. No request or response schema changed.
- API4 Resource consumption: not found. No list, body limit, or timeout changed. The index adds one entry per Division write.
- API9 Inventory: n/a. No route added or removed.
- API10 Third-party APIs: n/a. No outbound call.

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /divisions | ok: name and parent only; slug computed by the server (S10) | ok: the second request gets 409 at the check or at the index | ok: existing 401/403 tests | n/a: master data, no owner scope | n/a | n/a | n/a |
| PATCH /divisions/{id} | ok: same | ok: same, 409 not 500 | ok: existing 401/403 tests | n/a | n/a | n/a | n/a |

## Verification

| Command | Exit | Last output |
| --- | --- | --- |
| `go test -race -count=1 -run 'SiblingName' ./internal/modules/rbac/` (apps/api) | 0 | ok (RED before the code change: create 409 with the slug message, update 500) |
| `go test -race -count=1 ./internal/modules/rbac/...` (apps/api) | 0 | ok |
| `bun run --cwd apps/api typecheck` | 0 | go build ./... |
| `bun run --cwd apps/api gate` | 0 | golangci-lint 0 issues; sqlc diff clean; archtest ok |

Findings: none

Remediation: none needed.

Re-review: not needed (0 findings). The scan runs on the commit that adds this file.

Status: PASS
