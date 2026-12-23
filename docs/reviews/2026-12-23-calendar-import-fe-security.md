# Security review: calendar import, fe track (T58, T59, T60, T64, T66), self-review T61

Branch: `feature/calendar-import-fe`. Plan: `docs/plans/2026-12-22-calendar-privacy.md` (delta 2026-12-23). Reviewed range: `be6fcd4e..HEAD`, `apps/web/src`.
Reviewer: claude:sonnet (the worker that built the track; self-review, flow §7). The CODE gate is a separate review.

Scope: apps/web (`apps/web/src/app/api/files/calendar-*.ts`, `apps/web/src/app/(application)/calendar/changes/import.tsx`, `apps/web/src/app/(application)/calendar/source/`, `apps/web/src/features/calendar/entry-import*`, `source-import*`, `use.entry-import.ts`, `use.source-import.ts`, `components/entry-import-*`, `components/source-import-*`, `components/import/import-wizard.tsx`)

Skill: frontend-security-review

Findings: 2 nits, both dispositioned below

Remediation: no code change needed; the nits are accepted

Re-review: scan = CI (`bun run check:security` runs in CI; the sprint has no local gate). Local grep of the added production lines for `dangerouslySetInnerHTML`, `localStorage`, `sessionStorage`, `window.location`, `import.meta.env`, `process.env`, `eval(`, `new Function`: no hit.

Status: PASS

## Entry points reviewed: 7

1. **Entry upload route** `POST /api/files/calendar-import` → `handleCsvUpload` with `ENTRY_IMPORT_UPLOAD_RULE` → API `POST /import/entries/preview` (`calendar:manage`).
2. **Entry template route** `GET /api/files/calendar-import-template` → `handleCsvDownload` → API `GET /import/entries/template`.
3. **Source upload route** `POST /api/files/calendar-source-import` → `handleCsvUpload` with `SOURCE_IMPORT_UPLOAD_RULE` → API `POST /import/source/preview`.
4. **Source template route** `GET /api/files/calendar-source-template` → API `GET /import/source/template`.
5. **Server functions** `entryImportConfigFn`, `entryImportExecuteFn`, `entryImportStatusFn`, `sourceImportConfigFn`, `sourceImportExecuteFn`, `sourceImportStatusFn` (`requireSessionMiddleware`, `bffCall`).
6. **Pages** `/calendar/changes/import` and `/calendar/source/import` (guard `calendar:manage`).
7. **Menu items** "Impor Hari (CSV)" (`EntryImportMenu`) and "Unggah CSV SKB" (`source-page.tsx`).

## Findings

1. **nit, `entry-import.rules.ts` (S06): the body limit of the entry upload is the largest Settings value, not the live value.** The route cannot read `calendar.import.max_file_kib` (16 to 2,048 KiB). It allows 2,048 KiB plus 64 KiB for the envelope. The API checks the live value and answers 413 `IMPORT_FILE_TOO_LARGE`; the page also checks the live value from the config before the upload (`csvFileProblem`). Disposition: accepted. The BFF only guards memory.
2. **nit, `source-import.service.ts` and `entry-import.service.ts`: `sourceResultOf` and `entryResultOf` narrow the platform result with a cast.** The cast is checked by the field `run_id` or `requests`. A wrong shape gives `null`, and the page then shows the platform counters only. Disposition: accepted. The cast carries a `// reason:` comment.

## Checklist coverage

### 1. Authorization (FS01)
- Both pages have `beforeLoad: requirePermission(context.store, PERMISSIONS.calendar.manage)` (test `route-guards.test.ts`, which lists both files and fails for an unlisted route). The menu items sit behind `<Can perm={PERMISSIONS.calendar.manage}>` (test `entry-import-menu.test.tsx`: no item without the key). The data hooks `useEntryImportConfig`, `useEntryImportStatus`, `useSourceImportConfig`, and `useSourceImportStatus` use `skipToken` without `calendar:manage` (tests, `use.entry-import.test.tsx`, `use.source-import.test.tsx`). The API `RequirePerm` is the authority.
- The link to a created request (`/calendar/changes/$id`) needs `calendar:read`; every holder of `calendar:manage` also has it (`calendar:manage` depends on `calendar:read`).
- No inline super-admin logic.

### 2. Session, cookie, tokens (FS02, FA07)
- No token reaches browser code. `uploadCsv` sends the file and the `reason` to a same-origin route with `credentials: "same-origin"`. The token is added on the server. No cookie is set, no Web Storage is used.

### 3. BFF boundary, CSRF, request middleware (FS07, FS08, FD03)
- Each upload route calls `handleCsvUpload`, which checks CSRF (`isCsrfAllowed`), the session, the declared length, one file, the file size, and the `.csv` name or type before one API call (tests `entry-import.routes.test.ts`: 403 for a cross-site request, 401 without a session, 400 for a field outside the rule and for a non-CSV file, 413 for a long declared length, and no API call in each case).
- The entry rule declares the field `reason` only. The source rule declares no field. The execute server functions use `method: "POST"` with `requireSessionMiddleware`. The state-changing path of the browser is the app route or a POST server function; CSRF runs in `src/start.ts` for each.
- The execute body is `import_id` and nothing else (tests `entry-import.service.test.ts`, `source-import.service.test.ts`). The status query takes the `import_id` as a path parameter.
- No `fetch` to the API outside `api.server.ts`. The browser calls only the app routes. The old text route `/api/calendar/source-csv` is removed, so the app has one source upload path.

### 4. Env and bundle (FS05)
- No `VITE_*` value and no `process.env`. `entry-import.rules.ts` imports only types from the `.server` helper, so no server code reaches the client bundle (`vite build` exit 0).

### 5. Rendering untrusted content (FS03)
- No `dangerouslySetInnerHTML`. A sample cell, a calendar name, a company code, and a request name render as React text. Tests render `<img src=x onerror="alert(1)">` and `<b>x</b>` in these places and find no element and the text itself (`entry-import-wizard.test.tsx`). An issue code that the map does not know shows the generic text. No file value is used as `href` or `src`.

### 6. Redirects and navigation (FS04)
- `import_id` is the only search key of the import pages. It is parsed by `z.uuid()` (`entry-import-search.ts`); an invalid value is dropped by `parseListSearch`. All `navigate` targets are fixed paths. An unknown run (404) clears the key and returns to step 1.

### 7. Errors (FS06)
- No `error.stack` and no `console.*`. A 429 maps to the import text. A 409 and a 422 map to fixed texts. The API message shows only for an error without a known code, as for the other screens.

### 8. Client trust (FS01, FQ07)
- The client checks the file name, size, and the reason before the upload (UX only). The API checks the header, rows, caps, scope, and approval again. The execute button state (`valid_rows` 0, `error_rows` above 0 for the source) is UX; the API answers 400 `IMPORT_NO_VALID_ROWS` and 422 `IMPORT_HAS_ERRORS`.

## Test coverage of the `ui.md` rows (L230)

Each `Elements` row of `/calendar/changes/import` and `/calendar/source/import` maps to a test in `apps/web/src/test/calendar/entry-import/` or `source-import/`. Rows that had no test before T61 and now have one: the file control refuses a non-CSV file and a file over `max_file_kib`; "Kembali" goes to `/calendar/changes?scope=mine`; a warning issue shows its text and counts as a valid row; the rendering of cell and name values as text; an unknown issue code falls back to the generic text.

Known differences from `ui.md`, kept on purpose because they come from the platform parts:
- The alert above the counts reads "<n> baris punya masalah dan tidak akan diimpor." (platform), not the longer `ui.md` text.
- The platform counters of a completed run show "Diubah" (always 0). The `renderResult` slot cannot hide a counter.
- The confirm button reads "Impor" (platform); the trigger reads "Jalankan Impor".
