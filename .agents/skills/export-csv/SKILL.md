---
name: export-csv
description: 'CSV export in the Go API and the BFF: table report endpoints (ALL or SELECTED), the row cap, BOM, CRLF, formula escaping, permission keys, the activity log, and export buttons. Use to add or change an export; "export CSV", "unduh data", "export terpilih".'
---

# Export CSV (backend + frontend)

**Pattern (no HRIS implementation yet).** No HRIS module has a report or an export endpoint. This
skill describes the target design for the Go API and the BFF. The first export becomes the
reference (`references/reference-implementations.md`). Do not invent a symbol that this skill does not
mark as existing.

Exports render on the server. The browser asks the BFF for a file. The BFF calls the Go API and
returns the file. The Go API owns the filter, the row cap, the columns, the escaping, and the audit.

## 1. When to use

Use it for:
- A new CSV download for a list dataset, or a change to its columns, filter, or cap.
- A new export button (all rows or selected rows) on a list page.
- A plan that adds an export or a report download.

Do not use it for:
- The print or PDF layout of the same data → `print-report` (it shares the
  `/report/print` endpoint described here).
- A file upload → `file-upload` or `import-pipeline`.
- A Google Sheets mirror → `sheet-sync`.

**Tier:** `../import-pipeline/references/cross-track-common.md` → Tier. A new export endpoint or `*:export` key is
Standard at least. Endpoint plus button plus a new report schema is Full (flow §2).

### Which export path

| Need | Path | Status |
|---|---|---|
| A list dataset: all filtered rows or selected rows, CSV and print | `POST /<base>/report/csv` + `/report/print` | Standard for new work |
| More than 50,000 rows, or render time over the request timeout (60 s) | A River job → 202 + a download endpoint (`backend-jobs`) | Not built: open decision |
| Small data that exists only in the browser (no API source) | `exportToCSV` in `apps/web/src/components/ui/table/export.ts` | Review only: it has no formula escaping and uses LF; fix it first |
| XLSX | None. CSV is the default. XLSX needs an explicit user need | Not built: open decision; render in a worker (C01) |

Never export API list data in the browser from the loaded page. It holds one page only and
skips the server cap and the audit (FU06, S18).

## 2. Shared contract, backend, and frontend

The request, the response, the `reportRows` service, the routes, the request builder, the action
hook, the selection, and the buttons are shared with `print-report`. Read
`references/table-report-core.md` first. This skill adds only the CSV parts.

| Item | Source |
|---|---|
| Header list | The import header list (round trip; `references/backend.md`) |
| Permission key | `<module>:read`, or `<module>:export` when CSV needs its own key. Declare it in `packages/contract/permissions.yaml` |

Before a design promises that an export imports again, list the source of each export column (L337).

## 3. Backend (CSV only)

Details and code: `references/backend.md`.

| Layer | Work | Skill |
|---|---|---|
| Service | `reportCSV(ctx, req)` → `reportRows` → BOM + CRLF + escaped cells | `backend-endpoint` |
| Handler | `reportCSV` handler → activity log → `text/csv` response | `backend-endpoint` |
| Tests | `apps/api/internal/modules/<module>/*_test.go` (`references/tests.md`) | `backend-testing` |

Implement a cited export cap with a count before any row read. Never write a second cap (L355).

## 4. Frontend (CSV only)

Details: `references/frontend.md`. On `done` the hook shows the notification "CSV berhasil
diunduh".

Filename: the frontend `filename` decides the saved name, because the blob download ignores
`Content-Disposition`. Use an Indonesian, kebab-case name (`data-karyawan.csv`).

## 5. Tests

List (shared and CSV cases): `references/tests.md`. CSV cases: BOM + CRLF + formula escaping, and
the round trip into the import validator. Common rules (test-first, QA black box):
`../import-pipeline/references/cross-track-common.md`.

## 6. Plan task rows

Copy and adapt: `references/plan-rows.md`.

## 7. Checklist

- [ ] The read or `*:export` permission is on both report routes; the same key is on the FE `<Can>` (S01, S18, FS01).
- [ ] A count and the row cap run before any row read (S18).
- [ ] A read-only `RepeatableRead` transaction; ids bound in one set-based statement per step, no goroutine fan-out (C05, D09, L392).
- [ ] The sort column comes from an enum whitelist in the spec; a stable tie-break on the id.
- [ ] Cells escaped: formula prefix, quotes, CR/LF; UTF-8 BOM; CRLF line ends (S18).
- [ ] Write the CSV BOM as the `﻿` escape; agent edit tools normalize a raw U+FEFF and cannot fix it (L187).
- [ ] Export headers equal the import headers for every importable column.
- [ ] The activity log on both report handlers (S02, S18).
- [ ] `BodyLimit` (16 MiB) before the validator (S06).
- [ ] A rate limit on the report routes (S15).
- [ ] The BFF returns the file from a server route, not from a JSON server function.
- [ ] Buttons disabled while pending; SELECTED disabled at 0 rows (FU04).

## 8. Anti-patterns

| Do not | Do instead |
|---|---|
| Read all rows, then check the cap | Count first (S18) |
| Build CSV in the browser from the loaded page | Server `/report/csv` (FU06) |
| A new `GET /export?visibleColumns=` endpoint | `POST /report/csv` with `columns` |
| Translated enum labels or `"60 ML"` in CSV | Tokens and raw numbers (round trip) |
| `application/octet-stream` | `text/csv; charset=utf-8` (H05) |
| A CSV writer without escaping | One writer with formula escaping and RFC 4180 quoting |
| Browser code that calls the Go API | A BFF server route that calls it (ADR 0033) |
| Pass `page` or `take` in the report query | A strict report query schema rejects them (422) |

Primitives and target design: `references/reference-implementations.md`.
