# Security review: schedule-import, fe track (T50, T51, T52), self-review T53

Branch: `feature/schedule-import-fe`. Plan: `docs/plans/2026-12-22-schedule.md` (follow-up: assignment CSV import). Reviewed range: `678f61f0..HEAD`, `apps/web/src`.
Reviewer: claude:sonnet (the worker that built the track; self-review, flow §7). The CODE gate is a separate review.

Scope: apps/web (`apps/web/src/features/schedule/import`, `apps/web/src/app/api/files/schedule-assignment-import.ts`, `apps/web/src/app/api/files/schedule-assignment-import-template.ts`, `apps/web/src/app/(application)/schedule/assignments/import.tsx`, `apps/web/src/features/schedule/components/assignment-list.tsx`)

Skill: frontend-security-review

Findings: 1 nit, dispositioned below

Remediation: none needed

Re-review: scan = CI (`bun run check:security` runs in CI; the sprint has no local gate). Local grep of the added production lines for `dangerouslySetInnerHTML`, `localStorage`, `sessionStorage`, `window.location`, `import.meta.env`, `process.env`, `idempotency`: no hit. `verify-greps` (6a-6i): no hit.

Status: PASS

## Entry points reviewed: 5

1. **Upload**: `CsvUploadPanel` → `useFormAssignmentImportPreview` → `import.service.uploadPreview` → `uploadCsv` → file route `schedule-assignment-import.ts` → `handleCsvUpload` → `POST /api/app/schedule/assignments/import/preview` (`schedule:manage`; verify after the `be` merge, T47).
2. **Template**: `TemplateDownloadButton` → file route `schedule-assignment-import-template.ts` → `handleCsvDownload` → `GET .../import/template` (`schedule:manage`; verify after merge).
3. **Config**: `useAssignmentImportConfig` → `assignmentImportConfigFn` → `GET .../import/config` (`schedule:manage`; verify after merge).
4. **Execute**: confirm dialog → `useActionAssignmentImportExecute` → `assignmentImportExecuteFn` (POST, body `import_id` only) → `POST .../import/execute` (`schedule:manage`; verify after merge).
5. **Status**: `useAssignmentImportStatus` → `assignmentImportStatusFn` → `GET .../import/status/{import_id}` (`schedule:manage`; a foreign run answers 404, verify after merge).

## Checked, no issue

- **Authorization (FS01):** the route `import.tsx` has `requirePermission(context.store, PERMISSIONS.schedule.manage)`. The entry button sits in `<Can perm={PERMISSIONS.schedule.manage}>`. The hooks skip the call without `schedule:manage` (test: `schedule:roster:manage` is not enough). The page has no sidebar entry: it opens from the assignment list, as the calendar import does. Keys come from `PERMISSIONS`.
- **Session (FS02, FA07):** no token in browser code. Query keys carry the account id, not a token. The status and config keys hold `import_id` (a uuid) only.
- **BFF boundary (FS07, FS08, FD03):** the three server functions list `requireSessionMiddleware`; execute is `POST`. The file route checks CSRF (`isCsrfAllowed`), the session, the declared length, the file size, the CSV type, and refuses any text field (the rule declares none). The tests cover each refusal and show that no API call follows. Calls go through `bffCall` and `callAsSession` with contract paths.
- **Env (FS05):** no `VITE_*` or `process.env` use.
- **Rendering (FS03):** no HTML sink. Sample cells and row messages render as React text (AB12). Issue messages come from a fixed map keyed by code; an unknown code gets the fallback text.
- **Redirects (FS04):** the only targets are fixed routes (`/schedule/assignments`, `/schedule/assignments/import`). `import_id` is validated as a uuid by `QueryAssignmentImportSchema`.
- **Errors (FS06):** the error text comes from a fixed map, then the API message. No stack and no `console.*`.
- **Client trust (FF05, FS09 to FS12):** the execute body holds `import_id` and no mode, owner, or count. The contract has no `idempotency_key` here: a second execute of one run answers 409, and the API is the guard (BR43). The confirm dialog guards execute (FF08). No personal data in the URL.
- **Uploads (section 9):** the file input is hidden and opened by a `Button`. The browser file name is never used as a path.
- **Dependencies:** none added.

## Findings

1. **nit, `import.rules.ts` (S06): the BFF body limit is 8 MiB and the live limit is the Settings value `schedule.import.max_file_bytes` (first value 1 MiB).** The BFF guard is an outer guard; the API checks the live value and answers 413. The 8 MiB value is a guess until T44 fixes a Settings ceiling. Disposition: accepted. Lower it when T44 sets the ceiling.
