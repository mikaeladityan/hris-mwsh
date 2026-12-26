# Leave — API

Base `/api/app/leave`. After the contract lock, the source of truth is the OpenAPI path file `packages/contract/openapi/paths/leave.yaml` and the route file `apps/api/internal/modules/leave/routes.go`. This file lists endpoints, permissions, and error cases. It does not copy schema fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`. Rules: [README](README.md). Tables: [data.md](data.md). Flows: [flow.md](flow.md). Screens: [ui.md](ui.md).
The browser never calls these endpoints. The web server calls them with the BFF credential (ADR 0033).

Every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)).

All routes chain Authenticate, RequireActive, RequirePerm, Validate (S01). **S01 exception, a rule change.** The catalog `backend-dev-flow/references/rules.md` (S01, line 153) and `references/rules/security.md:50` limit the no-`RequirePerm` exception to eight named attendance routes. This design adds exactly these two `GET` routes to that list and to the BSEC001 allow-list: `GET /api/app/leave/me/balances` and `GET /api/app/leave/me/ledger`. No other `/me/` route exists in this module. The routes chain Authenticate, RequireActive, Validate and carry `x-permission: "-"`. The plan has a task "S01 and BSEC001 list change" with a review of another model family. Each route reads the employee from the token and never from the request. Tests: 401 without a token, and an isolation test that two employees read only their own rows (AC24). Every mutating endpoint writes the activity log in the same transaction (S02). Every body refuses an unknown field with 422. A mutation takes an `idempotency_key` (UUID) (S11). A missing key gives 422. The server never reads `units`, `balance`, or `kind` from a body, and never reads a `bucket` for a request-driven operation (AB1): the bucket there comes from the type. The manual adjustment is the one operation that takes a `bucket` and `days` from the client, and the server converts the days to half-day units. The form sends `days` (for example `0.5`), never `units` (AC18).

**Act-as.** The adjustment, the upload, and the type writes carry `x-guards: [forbid-act-as]`: an act-as token gets 403 `ACT_AS_BLOCKED`.

**Empty values.** An optional field that is empty is a missing key. `reason` is 10 to 1,000 characters; `""` gives 422.

**Ports (no HTTP).** `permohonan` calls `leave` through `platform/timeoffports` (`Ledger`, `TypeReader`) and `overtime` calls the `CompCreditor` port. These are not endpoints. See [flow.md](flow.md). They are the consumers of no route here.

## Endpoints

| Method | Path | Purpose and consumer | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/me/balances` | Own balances per bucket (`balance`, `held`, `available`) and the next lapse. Consumer: `/me/permohonan/saldo` | none (own rows) | 200 | 401 | implemented |
| GET | `/me/ledger` | Own ledger, keyset by `cursor`, `limit` ≤ 100 (user decision: infinite scroll, max 100 loaded). Consumer: `/me/permohonan/saldo` | none (own rows) | 200 | 401, 422 | implemented |
| GET | `/balances` | HR list of balances in the company access list: `page`, `take` ≤ 100 (default 25), `search`, `company_id`, `division_id`, `status`, `sortBy`, `sortOrder`. Consumer: `/cuti/saldo` | `leave:balance:read` | 200 | 401, 403, 422 | implemented |
| GET | `/balances/{employee_id}` | Balances and open lots of one employee. Out of scope and missing give the same 404 body. Consumer: `/cuti/saldo/$employeeId` | `leave:balance:read` | 200 | 401, 403, 404 | implemented |
| GET | `/balances/{employee_id}/ledger` | Ledger of one employee, `page`, `take` ≤ 100 (default 25). Consumer: `/cuti/saldo/$employeeId` | `leave:balance:read` | 200 | 401, 403, 404, 422 | implemented |
| POST | `/balances/{employee_id}/adjustments` | One adjustment: `bucket`, `days` (steps of 0.5, not 0), `reason`. Refuses the own balance. Takes `idempotency_key`; the same key with another payload gives 409 `IDEMPOTENCY_CONFLICT`. Consumer: adjust side panel | `leave:balance:adjust` | 201 (200 for a replay) | 401, 403 (own balance, act-as), 404, 409, 422, 429 | implemented |
| GET | `/lookups/employees` | Employee search for the filter (id, number, name; company scope). Consumer: `/cuti/saldo` | `leave:balance:read` | 200 | 401, 403 | implemented |
| GET | `/adjustment-imports/template` | CSV template with BOM and CRLF (import platform `ServeTemplate`). Consumer: wizard step 1 | `leave:balance:adjust` | 200 | 401, 403 | implemented |
| POST | `/adjustment-imports/preview` | Multipart: `file`, `reason`. Reads the file, checks each row, stores the valid rows in the run record. Consumer: wizard step 1 | `leave:balance:adjust` | 201 | 400, 401, 403, 413, 422 | implemented |
| POST | `/adjustment-imports/execute` | `import_id`. Queues the River job in one transaction (`InsertTx`). Consumer: the button `Jalankan Penyesuaian` on the summary, wizard step 3. Step 2 only shows the preview and opens the summary; it never calls this endpoint | `leave:balance:adjust` | 202 | 401, 403, 404, 409, 422 | implemented |
| GET | `/adjustment-imports/{import_id}/status` | Run state and progress. A run of another account gives 404, also for an Admin (BR18). Consumer: `/cuti/penyesuaian/$importId` | `leave:balance:adjust` | 200 | 401, 403, 404 | implemented |
| GET | `/adjustment-imports` | Upload history from `leave_adjustment_runs`: `page`, `take` ≤ 100 (default 25). Only the rows of the caller's own account, for every role. Consumer: `/cuti/penyesuaian` | `leave:balance:adjust` | 200 | 401, 403, 422 | implemented |
| GET | `/types` | Leave types, `page`, `take`, `active`. Consumer: `/master-data/jenis-cuti` | `master-data:manage` | 200 | 401, 403, 422 | implemented |
| GET | `/types/{id}` | One type with its attributes and the numbers in force today (read through `settings.Reader`). Consumer: type page | `master-data:manage` | 200 | 401, 403, 404 | implemented |
| POST | `/types` | Create a type: item and attributes in one transaction. A duplicate `code` gives 409. Needs the all-company access (data rule 9). Takes `idempotency_key` (`leave_commands`). Consumer: type page | `master-data:manage` | 201 (200 for a replay) | 401, 403 (not all-company, act-as), 409, 422, 429 | implemented |
| PATCH | `/types/{id}` | Change the name, the order, or an attribute. `code` is not changeable (422). A request in flight keeps its snapshot (BR12). Same authority and key rule as create. Consumer: type page | `master-data:manage` | 200 | 401, 403 (not all-company, act-as), 404, 409, 422 | implemented |
| POST | `/types/{id}/deactivate` | Deactivate. A new request cannot use the type. Global effect: same authority. Consumer: row action | `master-data:manage` | 200 | 401, 403 (not all-company, act-as), 404, 409 | implemented |
| POST | `/types/{id}/activate` | Activate again. Consumer: row action | `master-data:manage` | 200 | 401, 403 (not all-company, act-as), 404, 409 | implemented |

The generic Data Master write routes of `settings` refuse the kind `leave_type` ([`settings/delta-time-off.md`](../settings/delta-time-off.md) §3), so an item cannot exist without its `leave_types` row.

`master-data:manage` is an existing key, so `permissions.yaml` gets only two new keys: `leave:balance:read` and `leave:balance:adjust`. Reading the types for a request form is not an endpoint: `permohonan` reads them through the `TypeReader` port.

## List query

| Param | Values | Default |
|---|---|---|
| `page`, `take` | page ≥ 1; take 1–100 | 1, 25 |
| `search` | 2 to 100 characters, employee name or number | none |
| `company_id`, `division_id` | uuid | none |
| `status` | employee status (`ACTIVE`, `INACTIVE`) | all |
| `sortBy` | `employee_number`, `employee_name`, `annual_units` (D05) | `employee_number` |
| `sortOrder` | `asc`, `desc` | `asc` |

The own ledger uses `cursor` (opaque) and `limit` (1–100, default 30).

## Error cases (names, not text)

| Code | Status | When |
|---|---|---|
| `INSUFFICIENT_BALANCE` | 422 | An adjustment or a port hold would go below the available balance (BR7, BR15) |
| `NO_WORK_DAY` | 422 | The port counts 0 days (BR9) |
| `TYPE_NOT_ALLOWED` | 422 | Gender mismatch, or the type is inactive (BR13) |
| `EMPLOYEE_INACTIVE` | 422 | A hold or adjust for an inactive employee (BR20) |
| `SELF_ADJUST` | 403 | An adjustment of the own balance (BR15) |
| `IDEMPOTENCY_CONFLICT` | 409 | The same `idempotency_key` with a different payload hash (S11) |
| `NOT_PREVIEWED` | 409 | Execute before preview, or a second execute (import platform) |
| `LEDGER_CONFLICT` | 409 | `Release` for a request already used (AC10). Internal: it never reaches a client. The leave service resolves it or maps it to another code, so the spec lists no operation for it (amendment A6) |
| `TYPE_CODE_TAKEN` | 409 | A duplicate `code` on create |

A type in use is deactivated without a block, because a pending request keeps its snapshot (BR12). Activate on an active type and deactivate on an inactive type give 409.

## Contract notes (H06)

- Days on the wire: the adjustment body holds `days` (a number in steps of 0.5). Every response holds `units` (integers of half-days) and no `days` field. The client divides by 2 for display. One name, one meaning.
- Enums in the spec: `LeaveBucket`, `LeaveEntryKind`, `LeaveDeducts`, `LeaveDocumentRule`, `LeaveCountBasis`. They match the CHECK lists in [data.md](data.md) (L261).
- The import endpoints follow the import platform contract (`ImportPreview`, `ImportEnqueued`, `ImportRunStatus`). The module adds only the `reason` field to the preview part.
- The adjustment upload CSV has two headers: `EMPLOYEE_NUMBER` and `DAYS` (BR16). `DAYS` is a signed number in steps of 0.5. A formula cell gives the platform row issue `FORMULA_CHARACTER`. A file with one such cell is refused as a whole (AC21, AB6): the preview lists the issues, `valid_rows` is 0, and the run keeps no row for execute. The execute job reads the stored rows, not the file. It writes the operation reference `<import_id>:<row>` and skips a row that the state refuses at write time with the issue code of the preview.
