# Table report tests (CSV and print)

**Pattern (no HRIS implementation yet).** Test-first scope: `docs/conventions/testing-policy.md`.
No HRIS module has report tests. Frontend helper tests to extend live in `apps/web/src/test/lib/`.

## Contract

- The spec validator rejects: ALL with `selected_ids`; SELECTED without ids; empty or duplicate ids;
  duplicate columns; unknown columns; paging fields (`page`, `take`, `visibleColumns`).
- The print response rejects an unknown column key. `total` equals the row count.
- Run `bun run --cwd packages/contract gate`.

## Go (`apps/api/internal/modules/<module>/`)

Service (real test database, T04):
1. ALL returns every row of the filter in the requested order, not one page.
2. SELECTED returns only the selected rows, in the requested sort, with the id tie-break.
3. Over 50,000 output rows → 400 before any row is read. Use real rows in the test database. Never fake the database (T04).
4. A selected id that is gone, or outside the filter → 409.
5. Column projection: a mix of permitted and forbidden columns returns only the permitted ones; no
   permitted column → 400.
6. CSV: starts with the BOM bytes `EF BB BF`, lines end with CRLF, a text cell `=HYPERLINK(...)` comes back
   escaped, a cell with a comma or quote is quoted, a negative number is not escaped.
7. Round trip: export → parse the CSV → the import validator accepts every row.

Routes (`httptest`, T02):
- CSV 200 with `text/csv; charset=utf-8` and `attachment`.
- Print 200 with the success envelope.
- 401 for a request without a token.
- 403 for a token that lacks the route key.
- 413 over 16 MiB, also for a body that would fail validation (413 before validation, S06).
- 422 for mixed scope, duplicate ids, or another spec failure.
- The activity log row exists after a call.

Run: `bun run --cwd apps/api test`. Tests use the real Postgres and Redis through
`apps/api/internal/platform/db/dbtest`.

## BFF and frontend (`apps/web/src/test/<module>/`)

- CSV server route: same cases as `apps/web/src/test/me/file-route.server.test.ts` for CSRF (403) and
  session (401); a successful call returns `text/csv`; an API refusal keeps its status and message.
- Service (FQ07): the exact call (path, method, parsed body); a bad response shape throws.
- Request builder: drops `page`, `take`, `visibleColumns`; keeps known columns only; ALL has no
  `selected_ids`; SELECTED deduplicates ids.
- Hook: a second click while pending sends no request; an `ApiClientError` sets the error
  message; success revokes the object URL (stub `URL.createObjectURL` and `URL.revokeObjectURL`).
- Selection: a filter change clears the selection; a page change keeps it.
- Shared helpers: `apps/web/src/test/lib/`. Extend them only when you change the helper.
- Component test (`test:ui`) only for gating: the button is absent without the key (FQ02, FQ04).

Run: `bun run --cwd apps/web test:logic src/test/<module>`.

## Manual and UIT

- Open the CSV once in Excel or Numbers on macOS: accents and the first column header read
  correctly (BOM).
- QA report black box cases (`docs/qa/`, only when `docs/qa/README.md` requires a report): ALL with a filter, SELECTED across pages,
  selection reset after a filter change, user without the key, over-cap message, stale
  selection message.
- Ask the user before any browser run (FQ06).
