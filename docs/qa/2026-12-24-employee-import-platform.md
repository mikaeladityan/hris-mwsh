# QA report — employee import platform adoption

- Branch: `refactor/employee-import-platform`
- Plan: `docs/plans/2026-12-24-employee-import-platform.md`
- Module docs: `docs/modules/employee/` (BR60–BR69, AC137–AC152, AB38–AB41) and `docs/modules/import-platform/` (BR28, AC32)
- Tested code commit: `4c8216eb` — the last commit that changes code (spec description and regenerated files). The report commit is later (L384).
- QA holder: Claude Opus 5.5 (QA position) · Mode: solo
- Result: PASS (every white box row and every live black box row passes; the 27 NOT RUN black box rows rest on their covering tests, accepted by the user sign-off; no high or medium finding is open; Q1, Q2, and Q4 stay open as low items)
- Counts: black box 6 PASS, 0 FAIL, 27 NOT RUN; white box 17 PASS, 0 FAIL

## Black box

One row per case, from an `AC` row of the module README. Rows BB1 to BB27 had no live run. Each names, in Actual, the
automated test that covers the Expected clauses. The full verify of `699c395b` runs every named test (all exit 0).
The user signs the black box (solo mode).

Rows BB28 to BB33 are a live browser check of `/employee/import` on `699c395b`, on user request. Setup: dev API (port
3020), River worker, and web dev server (port 3001) on the dev database `hris_eip`. The database has the seeded Super
Admin only: no company, location, or employee type, so a staged row cannot be READY. The Orca browser took the
screenshots. They and the evidence notes are in `/tmp/employee-import-platform/browser/` (local, not committed, on user
request). The page console showed no error.

| ID | AC | Steps | Expected | Actual | Result | Evidence |
|---|---|---|---|---|---|---|
| BB1 | AC137 | Upload an HRIS-template file whose header is in another case with semicolons. | 201, batch STAGED, every header maps to its canonical column. | Covered by `TestStageImportHeaderInAnotherCaseWithSemicolons` and `TestAC137_TheHeaderNamesMatchWithoutCaseAndEdgeSpaces`. | NOT RUN | – |
| BB2 | AC137 | Upload a header-only file with the header `password`. | 400 `IMPORT_HEADER_INVALID`, `details.line` 1. | Covered by `TestAC137_AHeaderOnlyFileWithTheHeaderPasswordAnswersItsLine`. | NOT RUN | – |
| BB3 | AC138 | Upload a file with 101 columns (boundary: 100 columns pass). | 413 `IMPORT_FILE_TOO_LARGE`, no batch. | 101 columns: `TestAC138_TooManyColumnsOrAHugeCellAnswer413`, `TestImportUploadFileCodesHTTP`, `TestReadColumnAndCellCeilings`. No test passes a file of exactly 100 columns (Q1). | NOT RUN | – |
| BB4 | AC138 | Upload a file with one cell of 4,097 bytes; then one of 4,096 bytes. | 4,097: 413 `IMPORT_FILE_TOO_LARGE`, no batch. 4,096: accepted. | Covered by `TestAC138_TooManyColumnsOrAHugeCellAnswer413`, `TestAC138_TheCellLimitCountsBytesAndTrailingSpaces`, `TestReadColumnAndCellCeilings`. | NOT RUN | – |
| BB5 | AC138 | Upload a Talenta file whose `NPWP` cell holds 4,097 bytes, with `company_code` and `work_arrangement`. | 413 `IMPORT_FILE_TOO_LARGE`, no batch. | Covered by `TestAC138_ATalentaFileWithAHugeDiscardedCellAnswers413` and `TestImportUploadFileCodesHTTP`. | NOT RUN | – |
| BB6 | AC138 | Call the API upload with a third field `role`; with no `file` part; with a `company_code` of 21 characters (boundary: 20 passes). | 422 `VALIDATION_ERROR` before the handler, no batch; 20 characters answers 201. | Covered by `TestImportUploadRefusesUndeclaredAndRepeatedFieldsHTTP`. | NOT RUN | – |
| BB7 | AC139 | Upload the 35 Talenta headers in another case and with edge spaces, with `company_code` and `work_arrangement`. | Batch STAGED, source `TALENTA`, no financial value staged. | Covered by `TestStageImportTalentaHeaderInAnotherCase`, `TestStageImportTalenta`, `TestAC93_ATalentaFileIsDetectedInAnyCaseAndMappedToTheColumnList`. | NOT RUN | – |
| BB8 | AC140 | Upload a file over 5 MiB; 1,001 data rows at the default limit; a header `password`; an XLSX file. | 413 `IMPORT_FILE_TOO_LARGE`, 413 `IMPORT_ROW_LIMIT`, 400 `IMPORT_HEADER_INVALID`, 400 `IMPORT_FILE_INVALID`; no batch. | Covered by `TestImportUploadRefusalsHTTP` and `TestImportUploadFileCodesHTTP`. | NOT RUN | – |
| BB9 | AC140 | Set `employee.import.max_rows` to its maximum 2,000; upload 2,000 rows, then 2,001 rows. | 2,000 stages; 2,001 answers 413 `IMPORT_ROW_LIMIT`, no batch. | The rule is covered at the value 3 by `TestStageImportRowLimitFollowsTheSettingsValue` (3 pass, 4 answer 413, no batch). The value 2,000 is not run (Q2). | NOT RUN | – |
| BB10 | AC141 | Upload a file that answers 400 `IMPORT_HEADER_INVALID` on `/employee/import` step 1. | The error alert shows the fixed Indonesian text of the code from the shared map, not the server message; the file stays chosen. | Covered by `AC141 UI: after the user chose and uploaded a file, a 400 IMPORT_HEADER_INVALID shows the fixed text and the file stays chosen`, `describe("IMPORT_FILE_ERROR_MESSAGES (AC141)")`, `AC141 keeps the file code of a refused file, so the screen can show the fixed text`. | NOT RUN | – |
| BB11 | AC141 | Trigger a BFF refusal without a file code (`PAYLOAD_TOO_LARGE`). | The alert shows the BFF message. | Covered by `AC141 keeps the BFF message of a refusal that has no file code (for example PAYLOAD_TOO_LARGE)`. | NOT RUN | – |
| BB12 | AC142 | Click Unduh Templat CSV as a holder of `employee:import`. | File starts with `EF BB BF`, header of BR26 on line 1, CRLF; the BFF passes the bytes and only `Content-Type` and `Content-Disposition`. | Covered by `TestAC142_TheTemplateFileHasABOMCRLFAndTheThreeRows`, `TestImportTemplateHTTP`, `AC142 passes the bytes of the API (BOM included) and only Content-Type and Content-Disposition`, `AC142 UI: Unduh Templat CSV is a link to the BFF template route with the template file name`. | NOT RUN | – |
| BB13 | AC142 | Upload the downloaded template unchanged. | 400 `IMPORT_FILE_INVALID` (no data row). | Covered by `TestAC51_TheUnchangedTemplateHasNoDataRowAndIsRefused`. | NOT RUN | – |
| BB14 | AC143 | Upload cells `=1+1` in `full_name`, `+6281234567` and `+62 812` in `phone`. | `FORMULA_CHARACTER`, no issue, `INVALID_PHONE`. | Covered by `TestStageImportFormulaCheckAndThePhoneRule` and `TestAC100_ThePhoneRule`. | NOT RUN | – |
| BB15 | AC144 | Upload `<tab>Budi` in `full_name`, a quoted `"<carriage return>Sari"` in `birth_place`, and `-62812345` in `phone`. | No `FORMULA_CHARACTER` for the first two, staged `Budi` and `Sari`; `FORMULA_CHARACTER` for the phone. | Covered by `TestAC144_ALeadingTabOrCarriageReturnIsEdgeSpace` and `TestStageImportFormulaCheckAndThePhoneRule`. | NOT RUN | – |
| BB16 | AC145 | Upload a template file whose line 4 has no `full_name`; open step 2. | Row `row_number` 4, issue `{4, full_name, REQUIRED, ERROR}` with no `params`; the table shows "Baris 4". | Covered by `TestStageImportIssueItemCarriesTheSourceLine` and `AC145 UI: the first column shows the source line as Baris N from row_number (BR68)`. | NOT RUN | – |
| BB17 | AC145 | Show a row issue with an unknown code, and one with a null column. | Fallback text, never the code; the message alone. | Covered by `AC145 UI (BR64): an unknown code shows the fallback text and never the code` and `AC145 UI (BR64): a null or unknown column shows the message alone`. | NOT RUN | – |
| BB18 | AC146 | Choose a Talenta file with semicolons and another case on step 1 (state: reading the header line). | The upload button is disabled with "Membaca baris judul berkas…" while the first line is read. | Covered by `AC146 UI: while the first line is read, the button is disabled with the reading reason`. | NOT RUN | – |
| BB19 | AC146 | After the read (state: Talenta fields missing), set Perusahaan, then Mode Kerja, then upload. | Perusahaan and Mode Kerja show above the file chooser; the button stays disabled with the Talenta reason until both are set; the upload sends both values. | Covered by `AC146 UI: a Talenta file with semicolons and another case shows Perusahaan and Mode Kerja in the panel, above the file chooser` and `AC146 AC93 UI: the button stays disabled with the Talenta reason until both fields are set, then the upload sends both values`. | NOT RUN | – |
| BB20 | AC146 | Upload a Talenta file that the hint missed (API answers 400 `IMPORT_PARAMETERS_REQUIRED`), then a 429, then a new file. | The Talenta fields show and the file stays; the fields stay after the 429; a new file clears them. | Covered by `AC141 AC146 UI: after an upload of a file that the hint missed, a 400 IMPORT_PARAMETERS_REQUIRED shows the Talenta fields and keeps the file` and `BR45 BR65 UI: the Talenta fields learned from the API stay after a later 429, the next upload sends the params, and a new file clears them`. | NOT RUN | – |
| BB21 | AC147 | Send the BFF upload with an extra field `role`, a repeated `company_code`, no file, and two files. | 400 and no API call. | Covered by `AC147 AB41 answers 400 for an extra field \`role\` and calls no API`, `AC147 AB41 answers 400 for a repeated company_code and calls no API`, `AC147 answers 400 for no file and for two files, and calls no API`. | NOT RUN | – |
| BB22 | AC147 | Send the BFF upload and the BFF template request without a session; send the upload cross-site. | 401 and no API call; 403 for the cross-site request. | Covered by `answers 401 without a session and calls no API`, `AC52 answers 401 without a session and calls no API`, `answers 403 for a cross-site request and checks neither the session nor the API` (`import-file-route.server.test.ts`). | NOT RUN | – |
| BB23 | AC147 | Upload a valid Talenta file through the BFF with both fields. | The BFF forwards the file and both fields, and answers 200 with the BffResult when the API answers 201. | Covered by `AC147 forwards the file and the two Talenta fields and answers 200 with the BffResult when the API answers 201`. | NOT RUN | – |
| BB24 | Permission | Call the API upload and template with no token, and with a token without `employee:import`. | 401; 403. | Covered by `TestImportRoutesAnswer401And403` (unchanged, green). The hidden menu for a user without `employee:import` is unchanged by this branch. | NOT RUN | – |
| BB25 | AC149 | Upload a file with a header, a comment line, a blank line, then two data rows. | The data rows have the numbers 4 and 5. | Covered by `TestAC149_TheRowNumberIsTheSourceLine` and `TestStageImportRowNumberIsTheSourceLine`. | NOT RUN | – |
| BB26 | AC150 | Open the import pages of Data Master, schedule, and calendar; choose and upload a file. | The upload panel behaves as before (no new prop passed). | Covered by `describe("CsvUploadPanel (AC17)")` (unchanged cases) and `enables the upload button and hides the reason when blockReason is null or missing`, plus the unchanged suites of the three modules in the web gate. | NOT RUN | – |
| BB27 | AC151 | Read the rows of a batch staged before the deploy (stored issue without `row_number`, row 7). | Issue item `{7, email, INVALID_EMAIL, ERROR}`. | Covered by `TestImportReadRowsIssueItemTakesTheRowNumber`. | NOT RUN | – |
| BB28 | ui.md step 1 (idle) | Log in as Super Admin. Open `/employee/import`. | Step 1 shows the upload panel: Pilih Berkas, Unduh Templat CSV, and a disabled Unggah Berkas. | The panel shows Pilih Berkas, Unduh Templat CSV, and Unggah Berkas `[disabled]`; no Talenta field shows. | PASS | `shots/01-idle.png`, `shots/01b-idle-upload-panel.png` |
| BB29 | AC146 (reading) | Choose `talenta-upper-semicolon.csv` (35 headers, upper case, semicolons, edge spaces). A page observer records the text and the button state. | "Membaca baris judul berkas…" shows while Unggah Berkas is disabled. | The observer recorded `["reading","button-disabled=true"]`. The state is too short for a screenshot. | PASS | `evidence.txt` BB29 |
| BB30 | AC146 (Talenta fields missing) | After the read of BB29, look at the panel. | PERUSAHAAN* and MODE KERJA* show above the file chooser; Unggah Berkas stays disabled with the Talenta reason. | Both fields show empty above the file chooser with the file name; Unggah Berkas `[disabled]`; the reason under it reads "Pilih perusahaan dan mode kerja untuk file Talenta sebelum mengunggah." | PASS | `shots/03-talenta-fields-missing.png`, `evidence.txt` BB30 |
| BB31 | AC141 | Reload. Choose `header-password.csv` (HRIS header plus `password`). Click Unggah Berkas. | The alert shows the fixed text of `IMPORT_HEADER_INVALID` from the shared map; the file stays chosen. | `role=alert`: "Judul kolom tidak sesuai templat. Unduh templat CSV, lalu isi ulang.", equal to `IMPORT_FILE_ERROR_MESSAGES.IMPORT_HEADER_INVALID`; the file name stays. | PASS | `shots/04-error-alert.png` |
| BB32 | AC145, AC149 | Reload. Upload `hris-baris4.csv`: header, `#WAJIB`, `#CONTOH`, line 4 without `full_name`, line 5 with a name. | Step 2 shows the rows as "Baris 4" and "Baris 5"; row 4 has the required issue on Nama Lengkap. | Batch staged (`Format file: Templat HRIS`, Total 2, Error 2). First column: "Baris 4" (Nama Lengkap: Wajib diisi, and other issues) and "Baris 5" (Sari Dewi). | PASS | `shots/05-baris-n.png` |
| BB33 | BR68 (batch page) | Open Riwayat Impor, then the batch of BB32. | The batch page shows the same source lines. | `/employee/import/batches/<id>`, IMP-C07FA6C1, Belum Diajukan, Total 2, Error 2; rows "Baris 4" and "Baris 5" with the same issues. | PASS | `shots/06a-batch-list.png`, `shots/06-batch-page.png` |

AC148 (the old suites pass) and AC152 / import-platform AC32 (the `Spec.Choose` contract) have no screen and no
endpoint of their own. They are white box rows WB9 and WB10.

## White box

| ID | BR or X | Code location (path:line) | Test that proves it | Result | Note |
|---|---|---|---|---|---|
| WB1 | BR60 | `apps/api/internal/modules/employee/import_handler.go:52`, `apps/api/internal/platform/csvimport/read.go:110` | `TestImportUploadFileCodesHTTP`, `TestAC138_TooManyColumnsOrAHugeCellAnswer413`, `TestAC138_TheCellLimitCountsBytesAndTrailingSpaces`, `TestAC137_TheHeaderNamesMatchWithoutCaseAndEdgeSpaces`, `TestStageImportRowLimitFollowsTheSettingsValue` | PASS | Verify run on `699c395b` |
| WB2 | BR61 | `apps/api/internal/modules/employee/import_handler.go:52`, `apps/web/src/components/import/import-error-messages.ts:21`, `apps/web/src/features/employee/import/use.import-form.ts:36` | `TestImportUploadRefusalsHTTP`, `TestImportUploadFileCodesHTTP`, `describe("IMPORT_FILE_ERROR_MESSAGES (AC141)")` | PASS | |
| WB3 | BR62 | `apps/api/internal/modules/employee/import_handler.go:37` | `TestAC142_TheTemplateFileHasABOMCRLFAndTheThreeRows`, `TestImportTemplateHTTP`, `TestBR27_TheTemplateEndsLinesWithCRLFAndHoldsNoValueOfAnEmployee` | PASS | |
| WB4 | BR63 | `apps/api/internal/modules/employee/import_validate.go:82` | `TestStageImportFormulaCheckAndThePhoneRule`, `TestAC144_ALeadingTabOrCarriageReturnIsEdgeSpace`, `TestAC55_ACellThatStartsLikeAFormulaIsAnError`, `TestAC100_ThePhoneRule` | PASS | |
| WB5 | BR64 | `apps/api/internal/modules/employee/import_read.go:225` | `TestImportReadRowsIssueItemTakesTheRowNumber`, `TestStageImportIssueItemCarriesTheSourceLine`, `AC145 UI (BR64): an unknown code shows the fallback text and never the code` | PASS | Route tests check each response against the spec |
| WB6 | BR65 | `apps/web/src/components/import/csv-upload-panel.tsx:32` | `describe("CsvUploadPanel optional props onSelect and blockReason (AC146, AC150)")`, `AC146 UI: while the first line is read, the button is disabled with the reading reason` | PASS | |
| WB7 | BR66 | `apps/web/src/app/api/files/employee-import.ts`, `apps/web/src/app/api/files/employee-import-template.ts` | `describe("the route files of the employee import (AC147)")`, `AC147 AB41 answers 400 for an extra field \`role\` and calls no API` | PASS | |
| WB8 | BR68 | `apps/api/internal/modules/employee/import_parse.go:74`, `apps/web/src/features/employee/import/components/import-rows-table.tsx:26` | `TestAC149_TheRowNumberIsTheSourceLine`, `TestStageImportRowNumberIsTheSourceLine`, `TestStageImportPublishFailureStoresTheSourceLine`, `AC145 UI: the first column shows the source line as Baris N from row_number (BR68)` | PASS | |
| WB9 | BR67 (AC148) | – (all touched files) | The employee, csvimport, and web import suites of the full verify; each changed test names its row (CODE be r1–r3, CODE fe r1–r2) | PASS | |
| WB10 | BR69, import-platform BR28 (AC152, AC32) | `apps/api/internal/platform/csvimport/read.go:120`, `apps/api/internal/modules/employee/import_talenta.go:74`, `apps/api/internal/modules/employee/import_parse.go:38` | `TestReadChooseTrueUsesTheChosenSpec`, `TestReadChooseTrueDropsTheSignedColumnsOfTheFirstSpec`, `TestReadChooseTrueFlagsAPlusValueInAnUnsignedColumn`, `TestReadChooseFalseKeepsTheFirstSpec`, `TestReadWithoutChooseReadsAsBefore`, `TestReadChooseRefusedHeaderNamesLineAndCutsName`, `TestReadChooseNotCalledWithoutHeader` | PASS | |
| WB11 | A-ADP1 | `apps/api/internal/modules/employee/import_read.go:225` | `TestImportReadRowsIssueItemTakesTheRowNumber` | PASS | Accepted deviation: a batch staged before the deploy may answer `failed_row_number` 1 until it ends |
| WB12 | AB38 | `apps/api/internal/platform/csvimport/read.go:110` | `TestReadColumnAndCellCeilings`, `TestReadByteLimit`, `TestAC138_ATalentaFileWithAHugeDiscardedCellAnswers413` | PASS | |
| WB13 | AB39 | `apps/api/internal/modules/employee/import_validate.go:82` | `TestAB16_AFormulaStartAfterEdgeSpaceIsAnError`, `TestTrimThenFormulaCheck` | PASS | |
| WB14 | AB40 | `apps/api/internal/platform/csvimport/read.go:282` | `TestReadChooseRefusedHeaderNamesLineAndCutsName`, `TestReadHeaderDetailIsBounded`, `TestAC49_AHeaderNameInTheErrorIsCutAndHasNoControlCharacter` | PASS | |
| WB15 | AB41 | `apps/api/internal/modules/employee/import_handler.go:52`, `apps/web/src/app/api/files/employee-import.ts` | `TestImportUploadRefusesUndeclaredAndRepeatedFieldsHTTP`, `TestReadUploadFields`, `TestReadUploadFileCount`, `AC147 AB41 answers 400 for a repeated company_code and calls no API` | PASS | |
| WB16 | Auth (S01) | `apps/api/internal/modules/employee/import_routes.go:28` | `TestImportRoutesAnswer401And403`, `TestImportRoutesRefuseAFlaggedAccount` | PASS | Unchanged chain |
| WB17 | BR45 (Talenta fields) | `apps/api/internal/modules/employee/import_handler.go:52` | `TestImportUploadOfAnHrisFileIgnoresTheFieldsHTTP`, `BR45 BR65 UI: the Talenta fields learned from the API stay after a later 429, the next upload sends the params, and a new file clears them` | PASS | |

## Security evidence

| File | Status line | High or medium closed? |
|---|---|---|
| `docs/reviews/2026-12-24-employee-import-platform-be-security.md` | `Status: PASS` | yes, none open |
| `docs/reviews/2026-12-24-employee-import-platform-fe-security.md` | `Status: PASS` | yes, none open |

## Code review

| Record | Target | Verdict | Open items |
|---|---|---|---|
| `docs/reviews/2026-12-24-employee-import-platform-code-be-r3.md` | be track | APPROVED | none |
| `docs/reviews/2026-12-24-employee-import-platform-code-fe-r2.md` | fe track | APPROVED | none |
| `docs/reviews/2026-12-24-employee-import-platform-code-branch-r2.md` | whole branch | APPROVED | none |

## Findings

| ID | Severity | Finding | Status |
|---|---|---|---|
| Q1 | low | No test passes a file of exactly 100 columns. The tests prove only that 101 columns answer 413. The limit is the constant `MaxColumns` in one comparison, so an off-by-one shows only at the boundary. | open; accepted by the user or a follow-up test |
| Q2 | low | The row limit at its Settings maximum (2,000 and 2,001 rows) has no run. The rule is proved at the value 3 (`TestStageImportRowLimitFollowsTheSettingsValue`). | open; accepted by the user or a black box run |
| Q3 | low | No live black box run of `/employee/import` step 1 and step 2 (idle, reading, Talenta fields missing, error alert, "Baris N"). The UI tests cover each state. | fixed: live run BB28–BB33 on `699c395b` |
| Q4 | low (pre-existing) | Step 2 shows "Mode Kerja: Pola kerja tidak ditemukan": the column label is Mode Kerja, the message of `WORK_ARRANGEMENT_NOT_FOUND` says "Pola kerja". The text comes from `staging` (`docs/modules/employee/ui.md:409`, `apps/web/src/features/employee/import/import.labels.ts:138`). This branch does not change it (BR67). | open; a follow-up outside this branch |

## Sign-off

- QA: Claude Opus 5.5 (QA position), 2026-12-24
- Black box (solo mode: the user): signed, 2026-12-24 (end stop answer "black box OK", relayed by the coordinator)
