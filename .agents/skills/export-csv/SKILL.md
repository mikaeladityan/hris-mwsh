---
name: export-csv
description: CSV export end to end, backend and frontend in one skill — the typed table report endpoints (POST /report/csv and /report/print with scope ALL or SELECTED), the legacy GET /export endpoints, the 50,000-row cap checked with count() first, UTF-8 BOM + CRLF + formula-injection escaping, the header round trip with the import, permission keys (read or *:export), the activity log, and the frontend side (apiFetchBlob service, useActionTableReport, useTableReportSelection, GenericReportActions buttons, filename, and when the client-side helper in components/ui/table/export.ts is allowed). Use when you add or change an export or report download, a CSV column set, an export button, or a plan row for one, or when the user says "export CSV", "export Excel", "download data", "unduh CSV", "tambah tombol export", "export terpilih", "export semua", "laporan CSV", "CSV tidak bisa dibuka di Excel".
---

# Export CSV (backend + frontend)

Exports render on the server. The browser sends a typed request, receives a `Blob`, and saves
it. The server owns the filter, the row cap, the columns, the escaping, and the audit.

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
Standard at least. Endpoint plus button plus a new shared report schema is Full (flow §2).

### Which export path

| Need | Path | Status |
|---|---|---|
| A list dataset: all filtered rows or selected rows, CSV and print | `POST /<base>/report/csv` + `/report/print` | **Standard** at least for new work; Full per **Tier** above |
| Same, in an older module | `GET /<base>/export` + `GET /<base>/export/print` | Legacy (9 routes). Do not add new ones |
| More than 50,000 rows, or render time over the request timeout | BullMQ job → 202 + download endpoint (`backend-jobs` → long-running) | Not built yet: open decision |
| Small data that exists only in the browser (no API source) | `exportToCSV` in `apps/web/src/components/ui/table/export.ts` | **Review only**: no caller today; fix its escaping first |
| XLSX | None. CSV is the default; XLSX needs an explicit user need (several sheets, styling) | Not built: open decision; render in a worker (C01) |

Never export API list data in the browser from the loaded page: it holds one page only and
skips the server cap and audit (FU06, S18).

## 2. Shared contract, backend, and frontend

The request, the response, the `reportRows` service, the routes, the request builder, the action
hook, the selection, and the buttons are shared with `print-report`. Read
`references/table-report-core.md` first. This skill adds only the CSV parts.

| Item | Source |
|---|---|
| Header constants | `<X>_IMPORT_HEADERS` from the import contract (round trip; `references/backend.md`) |
| Permission key | `<module>:<scope>:read`, or `<module>:<scope>:export` when CSV needs its own key |

Before a design promises that an export imports again, list the source of each export column (L337).

## 3. Backend (CSV only)

Details and code: `references/backend.md`.

| Layer | Work | Skill |
|---|---|---|
| Service | `reportCsv(request)` → `reportRows` → BOM + CRLF + escaped cells | `backend-endpoint` |
| Controller | `reportCsvHandler` → `logActivity` → `csvResponse(buffer, "<x>-report.csv")` | `backend-endpoint` |
| Tests | `apps/api/src/test/reports/` pattern | `backend-testing` |

Implement a cited export cap with `assertReportSize` after a `count()`. Never write a new cap (L355).

## 4. Frontend (CSV only)

Details: `references/frontend.md`. On `done` the hook shows the notification "CSV berhasil
diunduh".

Filename: the frontend `filename` decides the saved name, because the blob download ignores
`Content-Disposition`. Use an Indonesian, kebab-case name (`pengeluaran-fg.csv`).

## 5. Tests

List (shared and CSV cases): `references/tests.md`. CSV
cases: BOM + CRLF + formula escaping, and the round trip into `<X>ImportRowSchema`.
Common rules (test-first, QA black box): `../import-pipeline/references/cross-track-common.md`.
The legacy `docs/testing/table-export-print-fe-uit.md` stays as history.

## 6. Plan task rows

Copy and adapt: `references/plan-rows.md`.

## 7. Checklist

- [ ] Read or `*:export` permission on both report routes; same key on the FE `<Can>` (S01, S18, FS01).
- [ ] `count()` and `assertReportSize` before any row read (S18).
- [ ] Read-only `RepeatableRead` transaction; ids bound in one set-based statement per step, no `Promise.all` fan-out (C05, D09, L392).
- [ ] Sort column from a `z.enum` whitelist; stable tie-break on the id (D05).
- [ ] Cells escaped: formula prefix, quotes, CR/LF; UTF-8 BOM; CRLF line ends (S18).
- [ ] Write the CSV BOM as the `\uFEFF` escape; agent edit tools normalize a raw U+FEFF and cannot fix it (L187).
- [ ] Export headers equal the import headers for every importable column.
- [ ] `logActivity` on both report handlers (S02, S18).
- [ ] `bodyLimit(REPORT_MAX_BODY_BYTES)` before `validate` (S06).
- [ ] FE service parses the request and the print response with shared schemas (FT03).
- [ ] Buttons disabled while pending; SELECTED disabled at 0 rows (FU04).

## 8. Anti-patterns

| Do not | Do instead |
|---|---|
| Read all rows, then check the cap | `count()` first (S18) |
| Build CSV in the browser from the loaded page | Server `/report/csv` (FU06) |
| New `GET /export?visibleColumns=` endpoint | `POST /report/csv` with `columns` |
| Translated enum labels or `"60 ML"` in CSV | Tokens and raw numbers (round trip) |
| `application/octet-stream` | `csvResponse` → `text/csv; charset=utf-8` (H05) |
| ExcelJS CSV without escaping | Manual RFC 4180 writer with formula escaping |
| `fetch` + `URL.createObjectURL` in a component | Service → `useActionTableReport` → `downloadTableReportCsv` (FA02) |
| Pass `page`/`take` in the report query | Strict report query schema rejects them (422) |

Canonical implementations and drift: `references/reference-implementations.md`.
