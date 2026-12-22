# RBAC — API changes

| Method | Path | Permission | Change | Status |
|---|---|---|---|---|
| GET | `/divisions` | `requireAnyPerm(RBAC_READ_KEYS)`; `visibility=hidden\|all` needs `system:division:manage` | Query `visibility` (#114) | implemented |
| PUT | `/roles/:id/permissions` | `system:role:manage` | none (#111 is UX only) | implemented |
| GET | `/permissions` | `requireAnyPerm(RBAC_READ_KEYS)` | Additive: `level`, `depends_on` on every item | implemented |

## Import of divisions and positions — planned

Status: `planned` ([plan](../../plans/2026-12-23-master-data-import.md)). Rules: `README.md` BR9–BR12 and `settings` BR41–BR59. Shape, error codes, and shared schemas: [`settings/api.md`](../settings/api.md) → Import (Data Master). All routes chain Authenticate → RequireActive → RequirePerm → Validate (S01); a mutating route writes the activity log (S02).

| Method | Path | Permission | Consumer | Notes | AC |
|---|---|---|---|---|---|
| GET | `/divisions/import/template` | `system:division:manage` | "Impor Divisi" page | Header `name`, `parent_path`; one `#CONTOH` row | AC17 |
| POST | `/divisions/import/preview` | `system:division:manage` | Upload step | Multipart `file`; 201 shared preview reply (review); valid-row actions `create` and `skip` only (no `update`) | AC12, AC13, AC14, AC16 |
| POST | `/divisions/import/execute` | `system:division:manage` | "Jalankan Impor" | Body `import_id` (no `mode`); 202; error mapping as `settings/api.md` (404, 409, 400 expired, 400 no valid rows) | AC12 |
| GET | `/divisions/import/status/{import_id}` | `system:division:manage` | Loader and result | Uploader only | AC17 |
| GET | `/positions/import/template` | `system:position:manage` | "Impor Posisi" page | Header `name`, `is_cross_division`; one `#CONTOH` row | AC17 |
| POST | `/positions/import/preview` | `system:position:manage` | Upload step | As above; key = `name` | AC15 |
| POST | `/positions/import/execute` | `system:position:manage` | "Jalankan Impor" | Body `import_id`; 202; error mapping as `settings/api.md` | AC15 |
| GET | `/positions/import/status/{import_id}` | `system:position:manage` | Loader and result | Uploader only | AC17 |

Route clash check: the new literal paths must not clash with `/divisions/{id}/visibility`, `/divisions/{id}/hard`, or `/positions/{id}` in the Go mux. The route registration test of the `be` task covers it.

Import columns:

| `list` | Key | Columns in order | Rule |
|---|---|---|---|
| divisions | `name` under `parent_path` (BR8) | `name` R, `parent_path` | `name` 1–100 characters with a letter or digit; `parent_path` per BR9 |
| positions | `name` (without regard to case) | `name` R, `is_cross_division` | `name` 1–100; the flag per BR11 |

Neither list has an update column: the import creates or skips (BR10). It has no `slug`, `rank`, `is_system`, or `deleted_at` column.

Details of the Division list: `apps/api/docs/application/rbac/division/README.md` §3.4.
