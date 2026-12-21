# Table report tests (CSV and print)

Test-first scope: `docs/conventions/testing-policy.md`. Existing evidence to copy:
`apps/api/src/test/reports/master-reports.{service,routes}.test.ts`,
`apps/web/src/test/reports/master-reports.service.test.ts`, `master-reports.test.tsx`,
`issuance-csv-actions.test.tsx`.

## Shared contract (`packages/shared`)

- `Request<X>ReportSchema`: ALL without `selected_ids`; SELECTED with 1–50,000 unique ids;
  rejects mixed scope, empty or duplicate ids, duplicate columns, unknown columns, and paging
  fields (`page`, `take`, `visibleColumns`).
- `Response<X>ReportSchema`: rejects an unknown column key and `total !== rows.length`.

## Backend (`apps/api/src/test/<module>/` or `apps/api/src/test/reports/`)

Service (real test database, T04):
1. ALL returns every row of the filter in the requested order, not one page.
2. SELECTED returns only the selected rows, in the requested sort, with the id tie-break.
3. Over 50,000 output rows → 400 before any row is read. Use real rows in the test database, as
   `master-reports.service.test.ts` does ("preflights final emitted rows"). Never spy on Prisma (T04).
4. A selected id that is gone, or outside the filter → 409.
5. Column projection: a mix of permitted and forbidden columns returns only the permitted ones; no
   permitted column → 400.
6. CSV: starts with the BOM (`﻿`), lines end with CRLF, a cell `=HYPERLINK(...)` comes back
   escaped, a cell with a comma or quote is quoted.
7. Round trip: export → parse CSV → `<X>ImportRowSchema.safeParse(row)` succeeds for every row.

Routes (`app.request`, T02):
- CSV 200 with `text/csv; charset=utf-8` and `attachment`.
- Print 200 with the `sendSuccess` envelope.
- Assert 401 for a request without a token (T02).
- Assert 403 for an `is_system: false` token that lacks the route key.
- 413 over 16 MiB, also for a body that would fail validation (413 before validation, S06).
- 422 for mixed scope, duplicate ids, or another strict-schema failure.
- The activity log row exists after a call.

`src/lib/table-report.ts` has its own test: `apps/api/src/test/lib/table-report.test.ts`.

Run: `bun run --cwd apps/api test src/test/reports/` (or the module folder).

## Frontend (`apps/web/src/test/<module>/` or `apps/web/src/test/reports/`)

- Service (FQ07): `vi.mock("@/lib/api")`; `apiFetchBlob` called once with
  `("/<base>/report/csv", { method: "POST", json })`. The print call: exact
  `apiFetchMock.mock.calls` (path `/<base>/report/print`, method, parsed body); a bad response
  shape throws.
- Request builder: drops `page`, `take`, `visibleColumns`; keeps known columns only; ALL has no
  `selected_ids`; SELECTED deduplicates ids.
- Hook: a second click while pending sends no request; an `ApiClientError` sets the error
  message; success revokes the object URL (stub `URL.createObjectURL` and
  `URL.revokeObjectURL`).
- Selection: a filter change clears the selection; a page change keeps it.
- Shared helpers: `src/test/lib/{print-report,table-report}.test.ts`. Extend them only when you
  change the helper.
- Component test (`test:ui`) only for gating: the button is absent without the key (FQ02, FQ04).

Run: `bun run --cwd apps/web test:logic src/test/<module>`.

## Manual and UIT

- Open the CSV once in Excel or Numbers on macOS: accents and the first column header read
  correctly (BOM).
- QA report black box cases (`docs/qa/`, only when `docs/qa/README.md` requires a report): ALL with a filter, SELECTED across pages,
  selection reset after a filter change, user without the key, over-cap message, stale
  selection message.
- Ask the user before any browser run (FQ06).
