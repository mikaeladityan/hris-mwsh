# Frontend Security Review — master-data-import (fe track, T18 to T25)

Skill: `frontend-security-review`. Plan: `docs/plans/2026-12-23-master-data-import.md` (task T26). Branch: `feature/master-data-import-fe`.

Scope: `apps/web` (diff `git merge-base origin/staging HEAD...HEAD -- apps/web/src`): `apps/web/src/app/api/files/` (three new file routes), `apps/web/src/app/(application)/master-data/import/`, `apps/web/src/app/(application)/settings/import/`, `apps/web/src/features/settings/master-data/import/`, `apps/web/src/features/organization/contract-type-import/`, `apps/web/src/features/rbac/import/`, `apps/web/src/components/import/` (three added parts), `apps/web/src/lib/` (`import-file-route.server.ts` params field, `import-limits.ts`, `import-search.ts`, `api-paths.ts`, `contract-types.ts`), and the three entry components (`master-data-list.tsx`, `contract-type-list.tsx`, `org-chart-toolbar.tsx`). Reviewed by hand against the checklist of `frontend-security-review`.

Entry points reviewed: 6

1. Settings preview: `MasterDataImportPage` → `useActionSettingsImport().preview` → `previewImport` → `uploadCsv` → file route `/api/files/settings-master-data-import` (`handleSettingsImportUpload`, then `handleCsvUpload`) → `POST /api/app/settings/master-data/import/{list}/preview`, key `master-data:manage` (+ `company:access:all` for `companies`).
2. Settings template: `<a href>` → same file route `GET` → `handleCsvDownload` → `GET .../{list}/template`, same keys.
3. Settings execute and status: hook → service → `settingsImportExecuteFn` (POST) and `settingsImportStatusFn` (GET) → `POST .../execute` and `GET .../status/{import_id}`, same keys.
4. Contract types: same chain, file route `/api/files/organization-contract-type-import`, fixed paths `/api/app/organization/contract-types/import/*`, key `master-data:manage`.
5. Divisions and positions: same chain, file route `/api/files/rbac-import?target=`, fixed map in `RBAC_IMPORT_PATHS`, keys `system:division:manage` or `system:position:manage`, each with `company:access:all` (`x-permission-also` in the spec).
6. Entry controls: "Impor CSV" link on the list tabs and on Jenis Kontrak, the "Impor CSV" menu of the org chart toolbar. They navigate only.

## Findings

Findings: 0 must fix, 0 should fix. Three items stay "verify after merge" (route side, no finding):

1. The Go routes carry `RequirePerm` with the keys of the spec (`x-permission` and `x-permission-also` are in `packages/contract/openapi/paths/{settings,organization,rbac}.yaml`). The handlers come from the `be` track. The whole-branch CODE review (O7) checks them against `routes.go`.
2. Status, execute, and preview answer 404 for a run of another account (BR54). A browser can send any `import_id`; the API scope is the boundary. Verify after merge.
3. The row issue codes `CONTRACT_TYPE_IN_USE` and `PARENT_CYCLE` are provisional (display only). A wrong code shows the fallback text and never blocks a flow. ARC confirms them at O7.

## Remediation

Remediation: none needed. Fixes made during the track and found by `typecheck` and `check:conventions`, not by this review: two typed `Link` and `navigate` errors, one FA05 relative import (commit `3d784178`).

## Re-review

Re-review: not needed (no finding). The checks below were run on the commits `c0027f55` to `ac50945d` and the docs commit `b6f71683`.

Commands run in this session (exit codes):

- `bun run --cwd apps/web test:logic src/test/lib/import-file-route.test.ts src/test/organization/import src/test/rbac/import src/test/settings/import`: 16 files, 156 tests, exit 0.
- `bun run --cwd apps/web test:ui src/test/components/import src/test/organization/import src/test/organization/contract-type.test.tsx src/test/rbac/import src/test/rbac/org-chart-toolbar-import.test.tsx src/test/settings/import src/test/settings/master-data-list.test.tsx`: 13 files, 219 tests, exit 0.
- `bun run --cwd apps/web typecheck` (heap 8 GiB): exit 0 (T25 run). `bun run --cwd apps/web check:conventions`: 0 errors (T25 run). `bun run --cwd apps/web build`: exit 0 (T24 run).
- `grep -rnE 'localStorage|sessionStorage|dangerouslySetInnerHTML|import\.meta\.env|process\.env|window\.location|eval\(|new Function'` over the new files: no hit.
- `bun .agents/skills/frontend-verify/scripts/verify-greps.ts --base $(git merge-base origin/staging HEAD)`: no hit (T25 run).
- Not run here, run in CI (policy N12): `bun run check:security` (scan rules FSEC001 to FSEC004), `bun run check:audit`, the full `gate`, and the browser or visual checks (none requested: "Browser verification: skipped — not requested").

## Coverage (owasp.md)

- Authorization: route guards call `requirePermission` through `requireSettingsImportAccess`, `requireContractTypeImportAccess`, and `requireRbacImportAccess`; a manage key without `company:access:all` is refused on a direct visit for companies, divisions, and positions; each rbac key opens only its own target (tests: `import-access.test.ts` in settings and rbac). The entry controls use `has` and `<Can>` with the same keys. The import pages have no sidebar entry (the entry is a button), so there is no `perm:` item to add. UX only; the API is the boundary.
- Injection and input: the file route takes `?list=` or `?target=` and checks it against a fixed list before any rule exists; an unknown value answers 404 and calls no API (tests). The API path comes from a fixed map or a fixed template; `fillPath` encodes the path param. The `import` search param passes a GUID check (`parseImportSearch`) and a bad value is dropped.
- Cryptographic and session: no token reaches the browser code (no atom, storage, URL, or log; grep clean). The routes use the existing session cookie path (`resolveContext`, `callAsSession`). No cookie is added.
- Idempotency and race conditions (double submit): the execute contract has no `idempotency_key`. The guard is the API: a second execute of one run answers 409 (BR52), which the page shows as "Impor ini sudah dijalankan.". The confirm dialog and `isExecuting` disable the button while pending; this is UX only. The lost-answer path: a failed status read shows "Periksa Status" and the run may still run (DS-M07); polling continues on a 5xx and stops on 401, 403, 429 (tested).
- N+1 (HTTP): one status call per poll, no call per row or in a loop. Calls are asserted exactly in the service tests (FQ07).
- Rendering: no `dangerouslySetInnerHTML`. Issue texts come from fixed maps; `{name}` placeholders take API `params` values and render as React text (escaped). The sample table renders cell values as text. The template link has a fixed `href` and a fixed `download` name.
- Redirects: back and import navigation use fixed paths and typed route params; no user value becomes a redirect target.
- Errors: the wizard shows `ApiClientError.message` (fixed Indonesian API text for 400 and 413) or fixed texts for 404, 409, 429, and the expired preview. No `error.stack`, no `console.*`.
- Uploads: the file input is hidden and opened by a `Button` (platform `CsvUploadPanel`). The route checks CSRF, the session, the declared length (411, 413), one `file`, the size (413), the `.csv` name or type (400), and refuses every text field that the rule does not declare (the rules declare none). The client file name is never a path or key. The template `GET` has no CSRF check by design (a safe method); the session check runs first.
- Env and bundle: no `VITE_*` value is added; `import-limits.ts` holds public constants only. No `.server.ts` file is imported by client code (the handlers sit in `*.server.ts` and are used by the app route files only).
- Dependencies: none added.

## Checked, no issue

- Server functions: all six new server functions list `requireSessionMiddleware` (grep counts match); execute is `POST`, status is `GET`; input goes through `apiInput`.
- File routes: the `params` field of `CsvUploadRule` and `CsvDownloadRule` is set only by the module handler from the checked value; the browser cannot set it.
- Client trust: the request holds `import_id` and `mode` only. `mode` is a user choice that the API validates as an enum. No owner, role, permission, or total goes to the API. Search params hold the run GUID only (FS11).
- Contract: no local DTO copy (types from `contract-types.ts`).

Status: PASS
