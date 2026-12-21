# Security review: address default race (be)

Branch: `bugfix/address-default-race`. Reviewed diff: commit 7b5c6c1 (`git diff 68f4864..7b5c6c1`).
Reviewer: claude:sonnet-5-5 (BE worker, task T2). Plan: `docs/plans/2026-12-21-address-default-race.md`.

Scope: apps/api/internal/modules/me (address.go, address_race_test.go)
Skill: backend-security-review

Section result: review done. Routes reviewed: 5 (`GET`, `POST /api/app/me/addresses`; `PATCH`, `DELETE /api/app/me/addresses/{id}`; `PATCH /api/app/me/addresses/{id}/default`).

## Change

`UpdateAddress` and `SetAddressDefault` in the default path map `pgx.ErrNoRows` to `notFound(addressNotFound)`.
Before, a parallel delete gave a 500. Now it gives a 404 and the transaction rolls back, so the old default stays.

## Checklist

- Business rules: the 404 on a deleted-meanwhile row has two tests (`TestSetDefaultOfAnAddressDeletedMeanwhileIs404`, `TestUpdateWithIsDefaultOfAnAddressDeletedMeanwhileIs404`). RED seen before the fix.
- Authorization (S01, S05): no route, middleware, or permission change. The `me/` self-service exception stays. Both writes keep `AND user_id = $2`, so own-row scope holds. The actor comes from the token.
- SQL (D04, D05, D09): no query change. No new query. No loop.
- Input (H02, H03): no spec or request change. 404 is listed in `packages/contract/openapi/paths/me.yaml` for both operations.
- Data exposure (H04, S03): the 404 carries the fixed message `addressNotFound`. The 500 path logged `no rows in result set`; this path no longer logs it. No user value or database text reaches the response.
- Integrity (D12, D14): the transaction takes `LockUser` first, as before. The lock order does not change. `ErrNoRows` returns an `*httpx.AppError`, so `db.InTx` rolls back and `ClearDefaultAddresses` is undone.
- Idempotency (S11): n/a, an address is not a balance, money, or a document.
- Activity log (S02): the handler writes it only after a successful service call. The 404 path writes no entry. Unchanged.

### Coverage (owasp.md)
- Idempotency: n/a: the change touches no balance, money, or document.
- Race conditions: found and fixed: the delete-while-waiting race answered 500. It answers 404 now. Checked: `LockUser` order, rollback of `ClearDefaultAddresses`. The race test covers both writes.
- N+1: not found: checked that the change adds no query and no loop.
- A01 Access control / API1 / API5 / API7: not found: checked own-row filter `user_id` on both writes and the unchanged route chain.
- A02 Misconfiguration / API8: n/a: no config or header change.
- A03 Supply chain: n/a: no dependency change.
- A04 Cryptography: n/a: no crypto code.
- A05 Injection: not found: checked that SQL stays in `queries.sql` and the diff adds no string-built SQL.
- A06 Insecure design / API6: not found: checked that the change adds no new business flow.
- A07 Authentication / API2: n/a: no token or session code changes.
- A08 Data integrity: not found: checked the transaction rollback keeps the old default.
- A09 Logging and alerting: not found: checked that the 404 path adds no log with user values. The activity log is unchanged.
- A10 Exceptional conditions: found and fixed: an expected `ErrNoRows` was an unhandled 500. It is now a handled 404.
- API3 Object properties: n/a: no response field change.
- API4 Resource consumption: n/a: no new query or body.
- API9 Inventory: not found: checked that the route table and the spec match. No route changes.
- API10 Third-party APIs: n/a: no outbound call.

### Abuse-case walk
| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| PATCH /api/app/me/addresses/{id} | ok (actor from token, S10) | ok (same result, S11 n/a) | ok (self-service, own row, S01 exception) | ok (404, `user_id` filter, S05) | n/a | n/a | n/a |
| PATCH /api/app/me/addresses/{id}/default | ok (actor from token, S10) | ok (same result, S11 n/a) | ok (self-service, own row, S01 exception) | ok (404, `user_id` filter, S05) | n/a | n/a | n/a |

Findings: none

Remediation: none needed.

Re-review: no findings, so no fix to re-check. Scan `bun run check:security` runs in the orchestrator step O7 on the commit that adds this file.

Status: PASS
