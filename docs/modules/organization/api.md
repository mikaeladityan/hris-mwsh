# Organization — API

Base `/api/app/organization`. The spec is the source after the contract lock: `packages/contract/openapi/paths/organization.yaml`. Every item is `implemented`. Rules: [README](README.md).

All routes chain Authenticate → RequireActive → RequirePerm → Validate (S01). Exception: the three lookups (`/lookups/*`, BR24) chain Authenticate and RequireActive and need no key. A mutating route writes the activity log (S02). A row of an employee outside the company access list answers 404 (S05, BR23).

## Endpoints

| Method | Path | Permission | Consumer (screen) | Notes | AC |
|---|---|---|---|---|---|
| GET | `/employees/{id}/assignments` | `employee:read` | Tab `Penempatan` | Query `as_of` (date, optional). Without `as_of`: the full history (live, closed, and cancelled rows), newest start first. With `as_of`: only the live and closed rows whose period contains that date; cancelled rows are left out | AC1, AC4, AC14, AC44 |
| POST | `/employees/{id}/assignments` | `employee:manage` | Page `Tambah Penempatan` | 201; body has `idempotency_key`; closes the previous live row of the same type (BR8) | AC1–AC3, AC5–AC9, AC11, AC12, AC15, AC18, AC20, AC21, AC39 |
| POST | `/assignments/{id}/cancel` | `employee:manage` | Cancel dialog | Body: `reason`. 409 if already cancelled | AC13 |
| GET | `/employees/{id}/contracts` | `employee:read` | Tab `Kontrak` | All rows | AC24 |
| POST | `/employees/{id}/contracts` | `employee:manage` | Contract panel | 201; `idempotency_key`; cap check BR19 | AC24–AC29, AC40 |
| POST | `/contracts/{id}/cancel` | `employee:manage` | Cancel dialog | Body: `reason` | AC13 |
| GET | `/contracts/expiring` | `employee:read` | Worklist | Paged (`page`, `page_size`), `within_days`, `company_id` | AC30–AC32 |
| GET | `/lookups/contract-types` | none (active account) | `Jenis Kontrak` table, contract panel | Fields: `id`, `name`, `category`, `default_months`, `active` only; all types, active and inactive | AC22, AC43 |
| POST | `/contract-types` | `master-data:manage` | `Jenis Kontrak` panel | 201; 409 on duplicate name. There is no `GET /contract-types`: reads use the lookup above | AC22 |
| PATCH | `/contract-types/{id}` | `master-data:manage` | `Jenis Kontrak` panel | 409 when the category changes and the type is used | AC22 |
| DELETE | `/contract-types/{id}` | `master-data:manage` | `Jenis Kontrak` | 409 when used | AC23 |
| GET | `/lookups/divisions` | none (active account) | Assignment page, `employee/ui.md` form | Fields: `id`, `name`, `active` only | AC35 |
| GET | `/lookups/positions` | none (active account) | same | Same fields; no `rank`, no permission data. A position whose every Role is protected (`rbac.IsProtectedRole`: the developer Role or a Role on a system position) is left out (BR24). A position with no Role stays | AC35 |

There is no edit endpoint for an assignment or a contract (BR8, AC10).

## Permission keys

No new key. This module uses `employee:read`, `employee:manage` (owned by `employee`), and `master-data:manage` (owned by `settings`). Settings gets three new `$list` URL values (`work-arrangements`, `assignment-types`, `status-change-reasons`) under its existing keys. The reference list kinds use underscores: `work_arrangement`, `assignment_type`, `status_change_reason`.

## Error cases

| Status | Code | Case |
|---|---|---|
| 404 | `NOT_FOUND` | Employee, row, or type outside the scope or missing |
| 403 | `FORBIDDEN` | Missing key; Jabatan not assignable (BR13); own account |
| 409 | `ASSIGNMENT_OVERLAP`, `CONTRACT_OVERLAP` | Same-priority overlap (BR3), contract overlap (BR17) |
| 409 | `EMPLOYEE_FINAL` | Employee is INACTIVE or CANCELLED (BR14) |
| 409 | `CONTRACT_TYPE_IN_USE` | Category change or delete of a used type |
| 422 | `NO_JABATAN_FOR_PAIR` | No Jabatan for (division, position) (BR12) |
| 422 | `PRIORITY_NOT_SET`, `MANAGER_CYCLE`, `INACTIVE_REFERENCE`, `BACKDATE_LIMIT`, `FIXED_TERM_LIMIT`, `END_DATE_RULE` | Rules BR2, BR6, BR7, BR9, BR19, BR17 |

## Idempotency (S11)

`POST` of an assignment or a contract takes `idempotency_key`. The table `organization_requests` holds (actor, key, `request_hash`, result id). The same key with the same hash replays the result. The same key with another hash answers 409 `IDEMPOTENCY_KEY_REUSED` (as `settings/api.md`). The row is inserted in the same transaction as the effect, after the request lock (step 1 of the lock order in [`employee/flow.md`](../employee/flow.md)). A failed request leaves no row. A parallel request with the same key waits for the lock and replays the committed result. The employee create function writes its own first assignment inside its transaction and does not use this table.

## Shared code used by `employee`

`platform/placement` holds the assignment insert core and the Jabatan resolve. The caller passes `store.DBTX`. `employee` calls it for the first primary assignment (A02, A08).

## Import of contract types — planned

Status: `planned` ([plan](../../plans/2026-12-23-master-data-import.md)). Rules: `README.md` BR27–BR30 and `settings` BR41–BR59. Shape, error codes, and shared schemas: [`settings/api.md`](../settings/api.md) → Import (Data Master). All routes chain Authenticate → RequireActive → RequirePerm → Validate (S01).

| Method | Path | Permission | Consumer | Notes | AC |
|---|---|---|---|---|---|
| GET | `/contract-types/import/template` | `master-data:manage` | Button "Unduh Templat" | CSV, BOM, CRLF; header `name`, `category`, `default_months`; one `#CONTOH` row | AC48 |
| POST | `/contract-types/import/preview` | `master-data:manage` | Upload step | Multipart `file`; 201 with the shared preview reply (the review); key = `name` (BR27) | AC45, AC46 |
| POST | `/contract-types/import/execute` | `master-data:manage` | "Jalankan Impor" | Body `import_id`, `mode`; 202; error mapping as `settings/api.md` | AC45, AC47 |
| GET | `/contract-types/import/status/{import_id}` | `master-data:manage` | Loader and result | Uploader only, else 404 | AC48 |

Error codes (decision 2026-12-23): an expired preview answers 400 `IMPORT_PREVIEW_EXPIRED` and a run with no valid row 400 `IMPORT_NO_VALID_ROWS`, the shared codes `importrun.CodePreviewExpired` and `importrun.CodeNoValidRows`. This module has no `{list}` path value, so the 422 of an unknown list does not apply; 404 stays for a foreign or unknown run.

The static segment `import` does not clash with `/contract-types/{id}`: the import paths have more segments and the `PATCH` and `DELETE` of `{id}` use other methods and depth.

Import columns:

| Column | Required | Rule |
|---|---|---|
| `name` | yes | Key; 1–100 characters; unique without regard to case |
| `category` | yes | `Tetap`, `Berbatas waktu`, `Lainnya`, or `PERMANENT`, `FIXED_TERM`, `OTHER` (BR28) |
| `default_months` | no | Integer 1–1200 |

Update columns (mode `update`): `category` (only for an unused type, BR29) and `default_months`.

## Contract changes

| Item | Change | Status |
|---|---|---|
| `paths/organization.yaml` | New file with the paths above | implemented |
| `components/organization.yaml` | `Assignment`, `Contract`, `ContractType`, `ExpiringContract`, lookups | implemented |
| `permissions.yaml` | No change | – |
| `paths/organization.yaml` | Four import paths under `/contract-types/import/` (additive) | planned ([plan](../../plans/2026-12-23-master-data-import.md)) |
