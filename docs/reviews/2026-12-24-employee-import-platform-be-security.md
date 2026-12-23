# Security review: employee import adopts the CSV import platform (be)

Branch: `refactor/employee-import-platform`. Plan: `docs/plans/2026-12-24-employee-import-platform.md` (T4, T7 to T10). Reviewed range: `cfcd6303..HEAD` (commits `fa992f46` T4, `3422160b` T7, `4cdd9942` T8, `5c20bb63` T8 lint fix, `2cbfe03a` T9, `ef56f395` T10).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review, ledger row `self-review BE`). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/modules/employee, apps/api/internal/platform/csvimport, apps/api/internal/contract, apps/api/internal/archtest
Skill: backend-security-review
Findings: no must-fix and no should-fix finding; 4 observations (O1 to O4), none a security defect, each with a proposed handling for the orchestrator
Remediation: none needed for a security defect. O1 needs an ARC decision on the wording of AC138 and AB41. The others change no code.
Re-review: first review of the track. The scan `bun run check:security -- --base cfcd6303e036a05520ec66847d8251aaf9728f12 --head HEAD` is run by the orchestrator (gate protocol, `orchestrator` O7); the worker did not fetch from the network.
Status: PASS

Routes reviewed: 2 changed (`POST /api/app/employee/import/batches`, `GET /api/app/employee/import/template`) and the 8 other import routes of the module (`config`, `batches` list, `batches/{id}`, `rows`, `submit`, `approve`, `reject`, `cancel`, `credentials`), read for a missing gate. The route table (`import_routes.go`) is unchanged: every route keeps Authenticate, RequireActive, its `RequirePerm` or `RequireAnyPerm`, and the request validator.

## What changed

- The upload handler reads the file with `csvimport.ReadUpload` (T9). `Spec.Choose` (T8) picks the Talenta or HRIS header list. The row number is the source line. The formula check is `csvimport.CheckFormula` with the phone rule of BR48.
- The template download is `csvimport.ServeTemplate` (T10). `BuildImportTemplate` returns the header and the note rows.
- The row list maps the stored issue to `ImportRowIssue` (T7). The contract lock (T4) removes `ResponseEmployeeImportIssue`.
- No migration, no query change (`go tool sqlc diff` is clean), no new permission key, no new dependency.

## Observations

1. **O1, route answer for an undeclared multipart field (S06, H03, AB41)**: through the route chain, a third field `role`, a request without the part `file`, and a declared field over its spec bound (`company_code` 20, `work_arrangement` 100) answer 422 `VALIDATION_ERROR` from the request validator, before the handler runs. The module docs (AC138, AB41) say 400 `IMPORT_FILE_INVALID` for the API. The request is refused and no batch exists, so the guard holds; only the code differs. The platform refusal (400 `IMPORT_FILE_INVALID` for an undeclared field, a repeated field, a second file, or a field over 2,048 bytes) stays the second line and is tested in `csvimport/upload_test.go`; the repeated field, the second file, and a declared field that holds a file answer 400 through the route (`TestImportUploadRefusesUndeclaredAndRepeatedFieldsHTTP`). Proposed handling: ARC changes the wording of AC138 and AB41 to "422 from the validator, 400 from the platform reader", or adds `additionalProperties: true` to `RequestEmployeeImportUpload` in a new contract change. The T4 lock is closed, so the worker did not change the spec. The BFF refuses the same input first (BR66, AC147).
2. **O2, A-ADP1 rows (H06)**: a row or a batch staged before the deploy can hold the number 1, and the spec now says `minimum: 2`. The response check runs only in tests (`dbtest.ValidateResponses`), not in production. The row list adds the row number to each issue at read time (`TestImportReadRowsIssueItemTakesTheRowNumber`, AC151), so old rows need no data change. Accepted deviation of the plan; no code change.
3. **O3, formula check and invisible characters (S18, S26, AB39)**: `CheckFormula` looks past `unicode.IsSpace` characters only. A cell that starts with a zero-width character (for example U+200B) before `=` is not a formula start for the check. The old employee check had the same gap, and the platform owns the function (it serves four imports). The risk is a spreadsheet that strips the character on open. Proposed handling: a platform change in a later job, not in this refactor.
4. **O4, plan check on `encoding/csv` (T10 Verification)**: `rg -l 'encoding/csv' apps/api/internal/modules/employee --glob '!*_test.go'` prints `import_credentials.go`. That file writes the credential file (BR55), a non-goal of the plan (the credential route keeps its own handler). The upload reader and the template writer no longer import `encoding/csv`. Proposed handling: the plan row of T10 names the credential writer as the one allowed file.

## Business rules without a test (L007)

None. The rows of this job map to tests: BR60 and BR69 (`TestAC49_*`, `TestAC137_*`, `TestAC138_*`, `TestStageImportHeaderInAnotherCaseWithSemicolons`, `TestStageImportTalentaHeaderInAnotherCase`, `csvimport` `TestReadChoose*`), BR61 (`TestImportUploadFileCodesHTTP`, `TestImportUploadRefusalsHTTP`, `TestAC47_*`, `TestAC46_*`), BR62 (`TestAC142_TheTemplateFileHasABOMCRLFAndTheThreeRows`, `TestImportTemplateHTTP`), BR63 (`TestStageImportFormulaCheckAndThePhoneRule`, `TestAC100_ThePhoneRule`, `TestAC55_*`), BR64 (`TestImportReadRowsIssueItemTakesTheRowNumber`, `TestStageImportIssueItemCarriesTheSourceLine`), BR68 (`TestAC149_TheRowNumberIsTheSourceLine`, `TestStageImportRowNumberIsTheSourceLine`, `TestStageImportPublishFailureStoresTheSourceLine`). BR65 and BR66 belong to the `fe` track.

## Checklist coverage

### 1. Authorization (S01, S05)
- Both changed routes keep the chain Authenticate, RequireActive, `RequirePerm(employee:import)` for the upload and the template. The T02 tests are unchanged and green (`TestImportRoutesAnswer401And403`, `TestImportRoutesRefuseAFlaggedAccount`). The six read and decide routes are untouched.
- The uploader is `auth.UserFrom(ctx)` in `StageImport`; the body gives no actor, company set, or status (S10). The company scope is read in the transaction (`rbac.CompanyScope`) as before; a company outside it answers like an unknown one (`TestStageImportCompanyScope`).
- The new `ImportFileRules` reads the Settings row limit only. It has no owner data and runs inside the handler after the permission check.

### 2. SQL (D04, D05, D09)
- No query changed. `go tool sqlc diff` is clean. No string-built SQL. `StageImport` still reads the lookups in a fixed number of statements: `TestStageImportStatementCount` (10 rows and 1,000 rows send the same count, at most 30) is green after the move of the row limit read to `ImportFileRules`.
- The row list keeps its hard page maximum and fixed order (`row_number`); T7 changed only the mapper.

### 3. Input (H02, H03, S06, S19)
- The upload route keeps `middleware.BodyLimit(importUploadBodyLimit)` (5 MiB plus 1 MiB) and the path in `uploadPaths`. `csvimport.ReadUpload` streams the multipart body and `Read` caps the file at `MaxBytes+1` before it parses.
- New limits: 100 columns and 4,096 bytes per cell, checked before the trim and before the discard of a Talenta column (`TestAC138_*`, `TestImportUploadFileCodesHTTP`). The row limit is the Settings value (1 to 2,000; the platform ceiling is 5,000, so `Limits.Check` never fails for a valid Settings value): `TestStageImportRowLimitFollowsTheSettingsValue`.
- Text fields: only `company_code` and `work_arrangement`; a repeated field, a second file, or a field that holds a file answers 400 (O1 for the validator layer).
- S19 (Talenta): the 8 discarded columns are cleared in the table and never copied to a row cell right after the read. The staged rows hold no value of them (`TestStageImportTalentaHeaderInAnotherCase`, `TestAC93_ATalentaFileIsDetectedInAnyCaseAndMappedToTheColumnList`, the dump check of `TestStageImportTalenta`). A Talenta cell over 4,096 bytes answers 413 even in a discarded column.

### 4. Data exposure (H04, E04, S03)
- A refused file answers a fixed English message with `details.detail` and `details.line` only. `detail` holds header names cut to 64 runes without control characters, at most 10 names, never a cell value (`TestAC49_AHeaderNameInTheErrorIsCutAndHasNoControlCharacter`, `TestBR24_ALineWithAnotherNumberOfCellsAnswers400AndNamesTheLineButNotTheValue`, `TestBR24_ABrokenQuoteAnswers400WithoutTheContent`). The old `details.header` and the Indonesian server text are gone.
- The issue item holds the column key, the fixed code, the severity, and the row number; `params` is never set by the employee import (AC145). No cell value is in the stored issues (`TestStageImportIssuesHoldNoValue`).
- No log call was added. The activity line of the upload is unchanged (batch id and counts).

### 5. Configuration (S04, S07, S08)
- No new variable, secret, or dependency. `bun run --cwd apps/api gate` includes `go vet`, `golangci-lint` (0 issues), `sqlc diff`, and the archtest. `vulncheck` and `check:audit` were not run: no dependency changed.

### 6. Jobs and integrations (J04, J06, C04)
- No job, args, or outbound call changed. The publish job still reads the stored row number; `failed_row_number` now holds the source line (`TestStageImportPublishFailureStoresTheSourceLine`).

### 7. Organization scope (S09)
- No organization or tenant boundary added.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- The upload creates one staged batch and no posting, balance, or approved document, so S11 (idempotency key) does not apply to it. The staged batch is not published without a submit and an approve by another actor (unchanged).
- The content hash uses the stored row number. The fixture and `StageImport` use the same source line, so submit and approve still agree (`TestStageImportPublishes`, `TestImportDecideContentChanged`).
- S18 (CSV): the formula check runs on the trimmed cell for every column; only the phone keeps its `+` rule, and a leading `-` stays an error (`TestAC144_*`, `TestStageImportFormulaCheckAndThePhoneRule`). See O3 for the invisible-character gap, which is not new.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- No new route, credential type, or outbound request. The template route sets `Cache-Control: no-store`, `Content-Type: text/csv; charset=utf-8`, and a fixed file name (S26).
- Cost (S22): the reader holds at most the 5 MiB body in memory; a file of blank lines is skipped record by record. The Settings read of `ImportFileRules` is one statement.

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /import/batches | ok: no actor, status, or company id is read from the body (S10) | ok: each call is one new STAGED batch, nothing is posted (S11 n/a) | ok: 401 and 403 tests | ok: a company outside the list reads as unknown (AB17, AC48) | ok: row limit and column and cell limits answer 413 | n/a | ok: AB38, AB39, AB40, AB41 tests (O1 for the validator layer) |
| GET /import/template | n/a | n/a | ok: 401 and 403 tests | n/a | n/a | n/a | ok: the template holds no row data and the example row starts with `#` |
| GET /import/batches/{id}/rows | n/a | n/a | ok: unchanged | ok: unchanged (AC61) | n/a | n/a | ok: no cell value in the issue (BR28) |

## Coverage (owasp.md)
- Idempotency: n/a: the change adds no balance, money, or document post; the upload stages rows that need a submit and an approve.
- Race conditions: not found: the change touches no write order. The batch reference retry (D03) and the publish locks are unchanged; the full employee suite ran with `-race` and passed.
- N+1: not found: `TestStageImportStatementCount` shows an equal statement count for 10 and 1,000 rows (at most 30).
- A01 Access control / API1 / API5 / API7: not found: both routes keep `RequirePerm(employee:import)`; the scope check returns 404; no outbound request.
- A02 Misconfiguration / API8: not found: the upload keeps its body limit and path in `uploadPaths`; no debug route. O1 records the validator answer.
- A03 Supply chain: n/a: no dependency changed.
- A04 Cryptography: n/a: no secret or hash change; the content hash input is the row number and the cells as before.
- A05 Injection: not found: no SQL change; the formula check runs on the trimmed cell (O3 for the invisible-character gap that exists today).
- A06 Insecure design / API6: not found: the abuse-case walk above; AB38 to AB41 have tests.
- A07 Authentication / API2: n/a: no login, refresh, or credential change.
- A08 Data integrity: not found: the activity line of the upload is unchanged; the hash and the publish agree on the source line.
- A09 Logging and alerting: not found: no log call added; refused files carry no cell value.
- A10 Exceptional conditions: not found: a refused file is a `*csvimport.FileError` mapped by `AppError`; a programmer error of the limits is a plain error and answers 500 without text; the template writer error is a 500 without text.
- API3 Object properties: not found: the issue item is a mapped generated type with no credential field; the upload body is validated by the spec (O1).
- API4 Resource consumption: not found: 5 MiB body, 100 columns, 4,096 bytes per cell, the Settings row limit (at most 2,000), and the 60 s request timeout.
- API9 Inventory: not found: no route added; the spec descriptions of the two operations name the platform behavior.
- API10 Third-party APIs: n/a: no third-party call.
