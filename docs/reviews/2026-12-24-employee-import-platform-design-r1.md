# Review: employee-import-platform DESIGN r1

- Reviewed commit: `95688365`
- Stage: DESIGN, round 1 of cap 5 (Full)
- Reviewer: AGY CLI through Orca workers (`--agent antigravity`), model `gemini-4-neon` (requested `gemini-4-neon-high`), effort `high`; user choice 2026-12-24 after the Codex Orca account hit its usage limit
- Slices: 3 (s1: the docs diff, 326 lines; s2: claims and `csvimport` code, 247 lines; s3: claims and employee, contract, and web code, 314 lines)
- Result: REVISE (4 high, 13 medium, 7 low over the three slices). Every finding accepted; fixes in the next commit.

## Slice 1: DESIGN review slice 1: REVISE (3 high, 5 medium, 2 low)

```text
Verdict: REVISE
Summary: The discovery and design delta has 3 high findings and 5 medium findings that must be resolved before planning. Approach A (calling csvimport.ReadUpload with Spec{AllowUnknown: true} and an empty column list) breaks the AB40 header-sanitization guard and introduces an undocumented check-order regression for header-only files, while AC147 directly contradicts AB41 on BFF multipart rejection. Several cross-doc mismatches remain across data.md, api.md, flow.md, ui.md, and README.md.

Findings:
- id: F1
  severity: high
  rule: S22, S26, E04, AB40
  path: docs/modules/employee/README.md:798, docs/modules/employee/README.md:842, apps/api/internal/platform/csvimport/read.go:236-288
  evidence: AB40 states that shortName in read.go cuts a malicious header (control characters or 10,000 characters) to 64 runes and drops control characters. Under Approach A (Spec{AllowUnknown: true}, empty column list), matchHeader in read.go:236-238 accepts every unknown header without calling shortName, and both shortName (read.go:268) and joinNames (read.go:282) are unexported so internal/modules/employee cannot call them when building *csvimport.FileError for unknown headers. Also, a 10,000-character header hits MaxCellBytes (4,096 bytes) at read.go:108-110 with 413 IMPORT_FILE_TOO_LARGE before header matching; the real attack is a header up to 4,096 bytes with control characters or over 64 runes, which would reach FileError.Detail unsanitized.
  fix: Export a header-error or sanitization helper from csvimport (and document it in docs/modules/import-platform/api.md), or adopt Approach B (spec chooser in csvimport) so matchHeader owns all unknown/missing header errors. Update AB40 from 10,000 characters to a size within MaxCellBytes (for example 4,000 characters).
- id: F2
  severity: high
  rule: BR60, BR61, AC140, AC148
  path: docs/modules/employee/README.md:842, docs/modules/employee/flow.md:177, apps/api/internal/platform/csvimport/read.go:107-138
  evidence: Under Approach A, csvimport.Read executes the entire row loop and the empty-rows check (if !headerSeen || len(tbl.Rows) == 0 -> IMPORT_FILE_INVALID "no data row", read.go:136-138) before returning Table to the module. Therefore, a header-only CSV with an invalid header (such as "password" or missing required columns) returns 400 IMPORT_FILE_INVALID instead of 400 IMPORT_HEADER_INVALID, and a file with an invalid header plus a malformed quote or >4,096-byte cell on row 2 returns IMPORT_FILE_INVALID or 413 IMPORT_FILE_TOO_LARGE before header validation. README.md:842 and flow.md:177 only acknowledge too many rows or wrong cell count, omitting the 0-data-rows and parse/cell-size regressions; AC140 does not state that its "password" header case requires a data row, and existing header-only tests under AC148 will regress.
  fix: Either adopt Approach B so header matching runs at read.go:118 before data-row checks and preserves the platform check order, or explicitly document the 0-data-rows and data-row parse/cell-size regressions in README.md (Approach A Risk and BR60), flow.md, AC140 (require at least one data row for header tests), and AC148.
- id: F3
  severity: high
  rule: BR66, AC147, AB41
  path: docs/modules/employee/README.md:787, docs/modules/employee/README.md:799, docs/modules/employee/api.md:257
  evidence: AC147 requires: "Given an upload with an extra field role, or two files, then the BFF answers 400 and calls no API." AB41 contradicts this: "handleCsvUpload forwards only declared fields (BR66, AC147); ReadUpload refuses undeclared fields (import-platform BR25)." If handleCsvUpload strips/drops undeclared fields and only forwards declared ones, it will call the API instead of answering 400 with no API call; if handleCsvUpload actually rejects undeclared fields and extra files with 400, AB41 misstates its behavior and docs/modules/employee/api.md:257 omits that BFF rejection contract.
  fix: Verify handleCsvUpload in apps/web/src/lib/import-file-route.server.ts and align AC147, AB41, and employee/api.md:257. Either update handleCsvUpload (and import-platform/api.md) to reject undeclared fields and multiple files with 400 and fix AB41, or revise AC147 to match forward-only behavior and rely on ReadUpload for 400 rejection.
- id: F4
  severity: medium
  rule: BR60, BR47
  path: docs/modules/employee/data.md:194, docs/modules/employee/data.md:202, docs/modules/employee/README.md:739
  evidence: Existing data.md:194 states: "the raw cell is the evidence (and the input of the content hash), the tidied and mapped values are what the preview showed and the publish writes". New data.md:202 states: "The staged cells are the trimmed cells of csvimport.Read (BR60). The stored values were trimmed before too, so content_hash ... stays stable inside one batch". These two statements conflict on whether raw-cell evidence columns previously preserved untrimmed input or were already trimmed; if raw columns stored untrimmed text, csvimport.Read trimming alters raw-cell evidence (including leading tabs in AC144).
  fix: Reconcile data.md:194 and data.md:202 by stating explicitly whether the raw-cell columns in employee_import_rows were previously trimmed or untrimmed, and document the exact effect of csvimport.Read trimming on stored raw evidence and content_hash.
- id: F5
  severity: medium
  rule: BR60, AC139, AC146
  path: docs/modules/employee/README.md:779, docs/modules/employee/README.md:842, docs/modules/employee/flow.md:173, docs/modules/employee/ui.md:374
  evidence: AC139 requires staging a Talenta file with "the 35 Talenta headers in another case". However, README.md:842 and flow.md:173 contrast "the 35 Talenta headers in order -> TALENTA" with "else the HRIS list without case", leaving case-insensitivity unspecified for Talenta. In ui.md:374, the pre-upload Talenta hint triggers "when the first line of the chosen file equals the Talenta headers", without specifying BOM stripping, comma/semicolon detection, trimming, or case-insensitive comparison, so a case-varied or semicolon-delimited Talenta file (AC139) would not show the required fields before upload (AC146).
  fix: Specify "the 35 Talenta headers in order without case (and trimmed)" in README.md:842 and flow.md:173, and specify BOM-stripped, comma/semicolon-aware, trimmed, case-insensitive Talenta header detection for the client hint in ui.md:374.
- id: F6
  severity: medium
  rule: BR65
  path: docs/modules/employee/ui.md:376, docs/modules/employee/ui.md:380, docs/modules/import-platform/ui.md:82
  evidence: employee/ui.md:380 requires the state "file chosen (the first line is read; the button waits for it)". In import-platform/ui.md:82, the only blocking prop added to CsvUploadPanel is blockReason?: string | null, which both disables "Unggah Berkas" and renders the string under the button. employee/ui.md:376 only defines a blockReason text for missing Talenta parameters (IMPORT_TALENTA_PARAMS_REASON) and defines neither a message nor a separate boolean disabled prop for the async header-read wait state.
  fix: Specify in both docs/modules/employee/ui.md and docs/modules/import-platform/ui.md how the async first-line read disables the button: either define the exact Indonesian blockReason copy shown while reading, or add an optional boolean disable prop (or clarify pending/checking behavior).
- id: F7
  severity: medium
  rule: H06, BR68, A-ADP1
  path: docs/modules/employee/api.md:255-256, docs/modules/employee/api.md:269, docs/modules/employee/README.md:826
  evidence: api.md:255 and api.md:269 change ResponseEmployeeImportRow.row_number to minimum 2, and ImportRowIssue.row_number has minimum 2. Two gaps exist: (1) api.md:256 also moves failed_row_number on GET /batches/{id} to the source line (BR68), yet api.md:269 (Contract changes) does not state whether failed_row_number changes its OpenAPI minimum; (2) A-ADP1 (README.md:826) keeps row_number = 1 for pre-deploy staging batches and synthesizes ImportRowIssue.row_number from it, emitting 1 against a contract declaring minimum 2 without documenting that temporary schema deviation in api.md.
  fix: State failed_row_number minimum explicitly in docs/modules/employee/api.md:269, and note the temporary row_number = 1 contract deviation for pre-deploy staging batches under A-ADP1 (or keep minimum: 1 on ResponseEmployeeImportRow.row_number if strict schema conformance is required during the 7-day window).
- id: F8
  severity: medium
  rule: BR64, BR67, BR68, AC145, A-ADP1
  path: docs/modules/employee/README.md:771, docs/modules/employee/README.md:785
  evidence: (1) BR67 (README.md:771) says "Behavior not named in BR60 to BR66 stays the same", which excludes BR68 (placed at line 768 between BR64 and BR65) even though its parenthetical explicitly cites "(row number, ...)". (2) AC145 (README.md:785, for BR64) asserts "an issue {column: full_name, code: REQUIRED, severity: ERROR} and the row number 4", using the old 3-field shape instead of explicitly asserting row_number: 4 on the ImportRowIssue item itself (and params omitted). Additionally, no AC verifies A-ADP1 (deserializing a legacy JSONB issue without row_number and populating ImportRowIssue.row_number from the row).
  fix: Update BR67 to cover BR60 to BR68 (or renumber BR65-BR68 sequentially). Rewrite AC145 to assert {row_number: 4, column: full_name, code: REQUIRED, severity: ERROR} (no params) on the issue item as well as row_number 4 on the row, and add an AC for legacy JSONB issue compatibility (A-ADP1).
- id: F9
  severity: low
  rule: -
  path: docs/modules/employee/README.md:739, apps/api/internal/platform/csvimport/read.go:111
  evidence: Codebase finding 3 cites read.go:133 for "Platform trims every cell in Read". In apps/api/internal/platform/csvimport/read.go, strings.TrimSpace(rec[i]) is on line 111; line 133 is tbl.Rows = append(tbl.Rows, Row{Number: line, Cells: rec}).
  fix: Update the citation in docs/modules/employee/README.md:739 from read.go:133 to read.go:111.
- id: F10
  severity: low
  rule: -
  path: docs/modules/employee/README.md:722, docs/modules/employee/README.md:731, docs/modules/employee/README.md:782, docs/modules/employee/flow.md:169, docs/prd/README.md:73
  evidence: Minor doc consistency issues: (1) employee/README.md:722 still reads "Status: discovery" with BR60-BR68 marked draft, README.md:731 still says "when Q4 needs them" after Q4 is decided, and docs/prd/README.md:73 stays "ready | SA" despite Adoption: design and all module design deltas being written; (2) flow.md:169 shows handler H passing max_rows to csvimport.ReadUpload before calling StageImport without showing where H fetches the dynamic employee.import.max_rows Settings value; (3) AC142 (README.md:782) says "starts with the bytes EF BB BF, the next line is the header of BR26", whereas a UTF-8 BOM precedes the header on line 1 with no newline in between.
  fix: Update status lines/draft markers and Q4 phrasing to reflect the design stage, show the Settings max_rows lookup before ReadUpload in flow.md, and change AC142 to "immediately followed by the header of BR26 on line 1".

Coverage: Reviewed the complete 326-line docs diff across docs/modules/employee/{README,api,data,flow,ui}.md, docs/modules/import-platform/{api,ui}.md, and docs/prd/README.md against internal consistency, acceptance testability, contract compatibility (H06), security rules (S06, S19, S22, S26, E04, CSV injection), and verified Approach A and read.go citations against apps/api/internal/platform/csvimport/read.go.
Limitations: Per the single-file check constraint, only apps/api/internal/platform/csvimport/read.go was opened beyond the excerpt. Other codebase citations (import_parse.go, import_validate.go, import_template.go, import_handler.go, upload.go, limits.go, formula.go, errors.go, components/employee.yaml, components/import.yaml, import-file-route.server.ts, csv-upload-panel.tsx, import-error-messages.ts, schedule/calendar message maps, and uploadPaths body limits) were not directly verified in slice 1.
```

### Dispositions (slice 1)

- F1 (high): accepted. The design moves to approach B: `csvimport.Spec.Choose` picks the Talenta spec at the header line, so `matchHeader` (with `shortName`) owns every header error. AB40 uses a 4,000-byte header.
- F2 (high): accepted. Approach B keeps the header check before the data rows. The remaining order changes (cell count before the row limit, the 413 limits) are listed in finding 1 and BR60.
- F3 (high): accepted. `handleCsvUpload` refuses an undeclared field, a repeated field, or a second file with 400 and calls no API (`apps/web/src/lib/import-file-route.server.ts:72`, `:80`). AB41 now says so; `api.md` names the BFF refusal.
- F4 (medium): accepted. The stored "raw" cells were already trimmed (`import_stage.go:64`, `:269`); `data.md` now says "raw cell = the trimmed file text".
- F5 (medium): accepted. Talenta and HRIS both match without case and edge spaces; `ui.md` names the client hint rule (`isTalentaHeaderLine` of `import-step-upload.tsx`: BOM stripped, comma, semicolon, or tab, trimmed, without case).
- F6 (medium): accepted. While the first line is read, `blockReason` is "Membaca baris judul berkas..." in both `ui.md` files.
- F7 (medium): accepted. `failed_row_number` gets minimum 2 in the contract; A-ADP1 names the temporary deviation of legacy staging rows.
- F8 (medium): accepted. BR67 covers BR60 to BR68 and BR69; AC145 asserts `row_number` on the issue item; AC151 covers a stored issue without `row_number`.
- F9 (low): accepted. Citation fixed to `read.go:113` and `read.go:83`.
- F10 (low): accepted. Status lines, the Q4 phrase, the Settings read in `flow.md`, and AC142 fixed.

## Slice 2: DESIGN review slice 2: REVISE (4 medium, 3 low)

```text
Verdict: REVISE
Summary: Four medium and three low findings exist between the employee adoption codebase findings/design decisions and the csvimport platform implementation. Approach A introduces wider check-order regressions than documented (notably header-only invalid CSVs returning IMPORT_FILE_INVALID instead of IMPORT_HEADER_INVALID), loses the header source line needed for details.line while leaving FileError.Detail sanitization unspecified, and the trimming and limits claims contain an incorrect line citation, a self-contradiction on OWASP CSV injection characters, and omitted newly refused file cases.

Findings:
- id: F1
  severity: medium
  rule: -
  path: docs/modules/employee/README.md:735, docs/modules/employee/README.md:843
  evidence: README.md:843 states Approach A check-order risk is only "too many rows or a wrong cell count". In apps/api/internal/platform/csvimport/read.go:93-141, Spec{AllowUnknown: true} causes Read to run all row checks before returning *Table to the module: (1) Input "bad_col1,bad_col2\n" (invalid header, 0 data rows) -> import_parse.go:127 returns 400 IMPORT_HEADER_INVALID, whereas read.go:139-140 returns 400 IMPORT_FILE_INVALID ("no data row") before the module checks headers; (2) invalid header + data-row CSV parse error or data-row > MaxColumns / > MaxCellBytes -> read.go:93-112 returns 400 IMPORT_FILE_INVALID or 413 IMPORT_FILE_TOO_LARGE before header validation. Also, README.md:735 claims shared check order, but on row maxRows+1 with wrong cell count, import_parse.go:143-147 checks maxRows first (413 IMPORT_ROW_LIMIT) while read.go:130-135 checks cell count first (400 IMPORT_FILE_INVALID), and read.go:73 omits the PK\x03\x04 prefix check from import_parse.go:56.
  fix: Document the full check-order deltas in README.md:735 and README.md:843 (header-only bad-header files returning IMPORT_FILE_INVALID, data-row parse/limit errors firing before module header validation, cell-count vs maxRows order reversal, and PK\x03\x04 omission), or adopt Approach B / a header-check hook if header-only IMPORT_HEADER_INVALID must be preserved.
- id: F2
  severity: medium
  rule: E04, S06
  path: docs/modules/employee/README.md:843, docs/modules/employee/README.md:853
  evidence: README.md:853 says a refused file answers fe.AppError() with details.detail and details.line. However, csvimport.Read (read.go:85, 119-128) assigns tbl.Headers = headers and never stores the header source line on Table. Scenario: a CSV with two leading # comment lines and an unknown or missing-required header on line 3 plus a valid data row on line 4 passes matchHeader (AllowUnknown: true); when the module later builds *csvimport.FileError{Code: CodeHeaderInvalid}, it cannot know the header was on line 3, so Line: 0 omits details.line (errors.go:24) while hardcoding Line: 1 is wrong—inconsistent with empty/duplicate headers caught inside Read (read.go:122, 236-248) which include details.line: 3. Additionally, shortName (read.go:240) is unexported, and README.md:843 does not specify sanitizing/truncating untrusted header names (like safeHeaderName at import_parse.go:217-228) before setting FileError.Detail, which errors.go:22 exposes verbatim in details.detail.
  fix: Either add an additive HeaderLine field to csvimport.Table or explicitly document that details.line is omitted for unknown/missing headers under Approach A; also specify sanitizing and truncating untrusted header names before populating FileError.Detail.
- id: F3
  severity: medium
  rule: CSV Injection
  path: docs/modules/employee/README.md:739, docs/modules/employee/README.md:750
  evidence: Three issues with the trimming and formula-injection claims: (1) Wrong line citation: README.md:739 cites read.go:133 for cell trimming, but rec[i] = strings.TrimSpace(rec[i]) is at apps/api/internal/platform/csvimport/read.go:113 (line 133 is the MaxRows check), alongside rd.TrimLeadingSpace = true at read.go:83. (2) Incomplete behavior and self-contradiction: README.md:739 mentions only leading tab + plain text stopping being an error, while README.md:750 claims "OWASP CSV Injection names =, +, -, @, tab, and carriage return as the dangerous first characters of a cell ... Both readers apply it." Because strings.TrimSpace (read.go:113) strips all leading Unicode whitespace, both leading \t and leading \r (e.g. quoted "\rAlice") are stripped before any formula check, so the platform reader does not reject either when followed by plain text (unlike import_parse.go:27-29 which kept raw cells for BR28). (3) read.go:113-117 trims before skippable(rec), whereas import_parse.go:232 checks HasPrefix(record[0], "#") on untrimmed cells, so a data row whose first cell starts with whitespace followed by "#" changes from a data row to a skipped comment row.
  fix: Fix the citation to read.go:113 (and read.go:83), document leading \r and leading-whitespace-# row skipping in README.md:739, and reconcile README.md:750 to state that csvimport.Read neutralizes leading \t and \r by trimming rather than rejecting them as formula errors (verifying impact on BR28 tests).
- id: F4
  severity: medium
  rule: S06, S19
  path: docs/modules/employee/README.md:740, docs/modules/employee/README.md:744, docs/modules/employee/README.md:852
  evidence: README.md:740 claims "only a cell over 4,096 bytes moves from the row issue TOO_LONG to a refused file." Against read.go:106-115 and import_parse.go:148-153, other inputs also change: (1) a >4,096-byte cell in one of the 8 discarded Talenta columns moves from silently ignored to 413 IMPORT_FILE_TOO_LARGE; (2) a quoted cell padded with whitespace to >4,096 bytes around a short value moves from valid (post-trim) to 413 IMPORT_FILE_TOO_LARGE because read.go:110 checks len(rec[i]) > MaxCellBytes before strings.TrimSpace at read.go:113; (3) header or data rows with >100 columns or a >4,096-byte header cell move from 400 IMPORT_HEADER_INVALID / IMPORT_FILE_INVALID to 413 IMPORT_FILE_TOO_LARGE, and quoted/indented # comment rows exceeding those limits move from skipped to 413 because read.go:106-112 runs before skippable at line 115. Also, README.md:740,744 omit new ReadUpload limits (upload.go:22-25): undeclared multipart fields, repeated fields, a second file part, or field values over MaxFieldBytes now fail with 400 IMPORT_FILE_INVALID. Finally, README.md:852 passes dynamic setting MaxRows: employee.import.max_rows directly to ReadUpload, where lim.Check() (upload.go:29, read.go:59) returns a non-FileError (500) if the setting is <= 0 or exceeds any platform cap.
  fix: Update findings 4 and 8 to list the full set of newly refused inputs (discarded Talenta cells, pre-trim >4,096B cells, >100-column / >4,096B headers and comment rows, and ReadUpload multipart field/duplicate/MaxFieldBytes rules), and specify that employee.import.max_rows is bounded within csvimport.Limits.Check() limits.
- id: F5
  severity: low
  rule: E04
  path: docs/modules/employee/README.md:741, docs/modules/employee/README.md:853, docs/modules/employee/README.md:857
  evidence: README.md:741 says employee answers "fixed Indonesian messages", but import_parse.go interpolates dynamic values in three errors: maxRows (import_parse.go:144), data row index (import_parse.go:147), and header name (import_parse.go:212). Also, README.md:741,853 state FileError.AppError answers details.detail and details.line without noting details.line is omitted whenever e.Line == 0 (errors.go:24: file size limit, non-text file, no data row, multipart errors). Finally, read.go:71,107,111 all return 413 IMPORT_FILE_TOO_LARGE ("file over the size limit", "too many columns", "cell over the size limit"), so mapping solely by code in IMPORT_FILE_ERROR_MESSAGES (README.md:857) will show a file-size message even when a small file fails on >100 columns or a >4,096-byte cell.
  fix: Correct finding 5 for dynamic messages and conditional details.line (Line > 0), and note or adjust the IMPORT_FILE_TOO_LARGE web message trade-off for column/cell limit refusals.
- id: F6
  severity: low
  rule: H06
  path: docs/modules/employee/README.md:737, docs/modules/employee/README.md:854
  evidence: README.md:737 notes ImportRowIssue.row_number has minimum 2, while pre-deploy staged batches store 1-based data row index (import_parse.go:26, first row has row_number = 1). README.md:854 (A-ADP1) claims a batch staged before deploy still reads because the API adds row_number from the row when returning ImportRowIssue. Scenario: a pre-deploy staging batch with an issue on its first data row returns ImportRowIssue{row_number: 1}, violating the minimum 2 schema constraint.
  fix: Note in A-ADP1 that legacy staging rows with row_number = 1 can temporarily violate ImportRowIssue minimum 2 until they expire (or clear pre-deploy staging batches on deploy).
- id: F7
  severity: low
  rule: -
  path: docs/modules/employee/README.md:843
  evidence: README.md:843 reads "the 35 Talenta headers in order -> Talenta; else the HRIS list without case (BR60), and an unknown, duplicate, or missing required header gives a *csvimport.FileError with code IMPORT_HEADER_INVALID." Placing "without case" only on the else branch makes Talenta case-sensitivity ambiguous (existing DetectImportFormat at import_parse.go:88-89 is case-insensitive). Also, matchHeader (read.go:236-248) already rejects empty and case-insensitive duplicate headers inside Read even with AllowUnknown: true, so duplicates never reach the module header match.
  fix: Clarify that both Talenta (35 headers in order) and HRIS header matching are case-insensitive, and clarify that empty/duplicate headers are rejected inside csvimport.Read while the module checks format, unknown headers, and missing required headers.

Coverage: Checked docs/modules/employee/README.md (lines 733-751 and 835-861) against apps/api/internal/platform/csvimport/read.go (lines 58-150 and 212-260), errors.go (lines 8-31), upload.go (lines 22-50), and the single opened file apps/api/internal/modules/employee/import_parse.go (lines 1-236).
Limitations: Did not open limits.go, formula.go, table.go, read.go outside lines 58-150 and 212-260 (e.g., error code constants at line 16 and detectSeparator), upload.go past line 50, import_validate.go, import_handler.go, import_template.go, or the other module docs/OpenAPI/web files due to the single-extra-file limit; thus exact limits.go constants/Check() caps, formula.go CheckFormula details, detectSeparator tie-breaking, and uploadPaths body limit value were not directly verified.
```

### Dispositions (slice 2)

- F1 (medium): accepted. Approach B removes the header-only regression. The cell-count-before-row-limit order and the missing `PK\x03\x04` check are listed in finding 1 (a ZIP file still has NUL bytes, so it answers 400 `IMPORT_FILE_INVALID`).
- F2 (medium): accepted. With approach B, `Read` builds the header error with its line and `shortName`.
- F3 (medium): accepted. Citation fixed; leading tab and carriage return are trimmed, not refused; a row whose first cell is spaces then `#` is now a comment row. The OWASP line now says the module checks, not the readers.
- F4 (medium): accepted. Finding 4 lists every new refusal (discarded Talenta cells, pre-trim cell size, 100 columns, header and comment rows, multipart field rules). `employee.import.max_rows` is bounded 1 to 2,000 (`hrsettings.go:62`), below the ceiling 5,000.
- F5 (low): accepted. Finding 5 names the dynamic employee messages and the conditional `details.line`. The shared text of `IMPORT_FILE_TOO_LARGE` names size, columns, and cell length.
- F6 (low): accepted. A-ADP1 names the deviation (same as slice 1 F7, slice 3 F1).
- F7 (low): accepted. Both formats match without case; empty and duplicate headers are refused inside `Read`.

## Slice 3: Design review slice 3: REVISE (1 high, 4 medium, 2 low)

```text
Verdict: REVISE
Summary: Slice 3 has 1 high, 4 medium, and 2 low findings across the adoption findings and design decisions. The highest-severity gap is that A-ADP1 (reading pre-deploy staged batches without a migration) emits row_number=1 inside ImportRowIssue, violating its OpenAPI minimum of 2. Approach A, the Talenta overlap claim, the formula/phone rules, and the shared web error-message contract also have verified mismatches against the code.

Findings:
- id: F1
  severity: high
  rule: H06, D11, BR64, BR68
  path: docs/modules/employee/README.md:854-855
  evidence: Pre-deploy staged batches store 1-based data row indices starting at row_number=1 (apps/api/internal/modules/employee/import_parse.go:149; packages/contract/openapi/components/employee.yaml:981-982 has minimum: 1). The SOP decision (A-ADP1) keeps no migration and states the API adds row_number from the stored row when answering ImportRowIssue, so a pre-deploy staged row 1 with an issue emits ImportRowIssue.row_number=1. That violates packages/contract/openapi/components/import.yaml:14-16, which defines ImportRowIssue.row_number with minimum: 2 ("Line 1 is the header"). The design also leaves unspecified whether ResponseEmployeeImportRow.row_number stays minimum: 1 (disagreeing with ImportRowIssue) or changes to minimum: 2 (breaking pre-deploy row 1 even without issues).
  fix: Because README.md:747 confirms no production batch exists and only staging can hold pre-deploy batches, either expire/purge legacy staging batches on deploy (or add a migration) and bump ResponseEmployeeImportRow.row_number to minimum: 2, or explicitly define how legacy row_number=1 rows avoid emitting an invalid ImportRowIssue.row_number=1.
- id: F2
  severity: medium
  rule: E04, S22, S26, BR60
  path: docs/modules/employee/README.md:843
  evidence: Approach A calls csvimport.ReadUpload with Spec{AllowUnknown: true} and no column list, then validates headers in the employee module and returns *csvimport.FileError (IMPORT_HEADER_INVALID). Against apps/api/internal/platform/csvimport/read.go, four gaps exist: (1) A header-only file with a bad header (0 data rows) hits read.go:136-138 and returns 400 IMPORT_FILE_INVALID ("no data row") instead of 400 IMPORT_HEADER_INVALID (previously import_parse.go:126), and >100 columns (read.go:106) or a cell >4,096 bytes (read.go:110) returns 413 IMPORT_FILE_TOO_LARGE before header validation; read.go:128-132 also checks wrong cell count before MaxRows, reversing import_parse.go:137-142. (2) matchHeader (read.go:245-258) already rejects empty and duplicate headers before row reading with herr.Line=line (read.go:121), whereas csvimport.Table (read.go:83, 123) does not expose the header source line, so module-constructed unknown/missing header errors cannot populate details.line accurately when blank or # comment lines precede the header. (3) shortName (read.go:275-285, strips control characters and truncates to 64 runes for S22/S26) and joinNames (read.go:288-294) are unexported in csvimport, so constructing FileError.Detail in internal/modules/employee bypasses them unless duplicated or exported. (4) Approach A says "the 35 Talenta headers in order -> Talenta; else the HRIS list without case (BR60)", leaving Talenta header case sensitivity unspecified.
  fix: Document all check-order deviations (including 0-row bad-header files and row-limit vs cell-count order), expose HeaderLine or a header-matching/sanitizing helper from csvimport (or specify S22/S26 control-char stripping and 64-rune truncation in employee), and state explicitly whether Talenta headers match with or without case.
- id: F3
  severity: medium
  rule: -
  path: docs/modules/employee/README.md:839
  evidence: README.md:839 claims Talenta and HRIS share four header names without case ("Gender", "Religion", "Email", "Grade"). apps/api/internal/modules/employee/import_talenta.go:37-38 shows Talenta also has a fifth shared header, "Phone", which maps to discard ("") while "Mobile Phone" maps to contract.EmployeeImportColumnPhone ("phone", also an HRIS header per import_validate.go:77). Unlike the other four, Phone is a semantic collision between HRIS (kept) and Talenta (discarded).
  fix: Update README.md:839 to include Phone in the overlapping header list and state that Phone maps to phone in HRIS but is discarded in Talenta (where Mobile Phone maps to phone).
- id: F4
  severity: medium
  rule: BR48
  path: docs/modules/employee/README.md:738
  evidence: Three mismatches around formula and phone rules: (1) README.md:751 claims "Both readers apply it" for OWASP CSV Injection, but neither ParseImportFile (import_parse.go) nor csvimport.Read (read.go) checks formulas; employee checks them in import_validate.go:77 (startsFormula), and csvimport.Read only stores signedSet(spec) (read.go:83) for a separate CheckFormula call. (2) README.md:738 says only a cell starting with a tab and plain text stops being an error, omitting carriage return ("\r"): import_validate.go:167 rejects both "\t" and "\r", and read.go:81 (TrimLeadingSpace) plus read.go:113 (strings.TrimSpace) strip both leading "\t" and "\r". (3) The SOP design table (README.md:849-860) omits how BR48 phone validation interacts with csvimport.CheckFormula and Spec.SignedColumns (read.go:225): import_validate.go:77 allows leading "+" on phone while rejecting "-", "=", and "@"; adding "phone" to SignedColumns risks allowing leading "-", while running CheckFormula without a phone rule rejects valid "+62..." numbers.
  fix: Correct README.md:751 (formula checks run in validation, not in either reader), add "\r" alongside "\t" in README.md:738, and add an SOP decision specifying that phone is excluded from Spec.SignedColumns and keeps the employee rule allowing only leading "+" while rejecting "-", "=", and "@".
- id: F5
  severity: medium
  rule: BR61
  path: docs/modules/employee/README.md:857
  evidence: README.md:740 notes that importUploadErrorMessage (apps/web/src/components/import/import-error-messages.ts:17) returns English error.message (contradicting its JSDoc at line 16) and defers fixing Data Master to a new PRD row, while README.md:857 adds IMPORT_FILE_ERROR_MESSAGES in the same file without stating whether importUploadErrorMessage uses it. Updating importUploadErrorMessage fixes Data Master in this branch (contradicting deferral); leaving it unchanged leaves a broken upload-error helper next to the new shared map in the same file. In addition, README.md:745 (Q4) adopts "the message helpers" in import-error-messages.ts, where COMMON_IMPORT_ISSUE_MESSAGES.FORMULA_CHARACTER (line 12) reads "Sel diawali + atau -. Hapus karakter itu dari sel.", omitting "=" and "@" (rejected by import_validate.go:167) and contradicting phone where "+" is allowed (BR48).
  fix: State explicitly whether importUploadErrorMessage is updated to read IMPORT_FILE_ERROR_MESSAGES (and fix its line 16 JSDoc) or whether employee uses a separate helper, and clarify whether employee keeps its own FORMULA_CHARACTER copy or updates COMMON_IMPORT_ISSUE_MESSAGES.FORMULA_CHARACTER to mention "=", "+", "-", and "@".
- id: F6
  severity: low
  rule: S19
  path: docs/modules/employee/README.md:739
  evidence: import_parse.go:114-116 drops Talenta financial/discard columns (NPWP, PTKP Status, Employee Tax Status, Bank Name, Bank Account, Bank Account Holder, BPJS Ketenagakerjaan, BPJS Kesehatan; import_talenta.go:28-35) per row during parsing so later steps cannot stage, log, or return them. Under Approach A, csvimport.Read (read.go:109-111, 133) buffers all 35 columns in tbl.Rows and enforces MaxCellBytes (4,096) on discarded columns too, meaning a >4,096-byte discarded Talenta column now triggers 413 IMPORT_FILE_TOO_LARGE (omitted from Finding 4 at README.md:739).
  fix: Add an explicit SOP note requiring Talenta discard columns to be projected out immediately after ReadUpload before validation/staging/logging (S19), and mention in Finding 4 that MaxCellBytes also applies to discarded Talenta columns.
- id: F7
  severity: low
  rule: -
  path: docs/modules/employee/README.md:737-745
  evidence: Several minor citation and spec inaccuracies: (1) README.md:737 contrasts "Employee: exact names (import_parse.go:190)" with "Platform: without case and edge spaces", but import_parse.go:191 already calls strings.TrimSpace(raw) and the exact-case match is importColumnIndex(name) at line 192. (2) README.md:738 cites read.go:133 for cell trimming (actual: read.go:113; line 133 appends Row) and import_validate.go:75 for the formula check (actual: line 77; line 75 is a comment). (3) README.md:740 cites import_parse.go:54 for "Ukuran berkas melebihi 5 MiB" (actual: line 53; line 54 is "}"). (4) README.md:745 cites csv-upload-panel.tsx:25 for internal file state and onFile-on-upload-button (line 25 is the function signature; file state is line 27, onFile prop is line 16, and the button call is past line 30). (5) README.md:858 adds optional onSelect and blockReason props to CsvUploadPanel without stating whether onSelect fires with null on file clear/rejection or how post-selection Talenta fields interact with uploadExtra (documented at csv-upload-panel.tsx:20 as above the file chooser).
  fix: Fix the five path:line and edge-space citations in README.md, and specify onSelect(null) clearing behavior and Talenta field placement (or cross-reference ui.md).

Coverage: Checked docs/modules/employee/README.md (lines 733-751, 835-end) against all excerpted files (apps/api/internal/modules/employee/import_parse.go, import_validate.go, import_talenta.go; packages/contract/openapi/components/employee.yaml, import.yaml; apps/web/src/components/import/csv-upload-panel.tsx, import-error-messages.ts; apps/web/src/lib/import-file-route.server.ts) plus one opened repo file (apps/api/internal/platform/csvimport/read.go) covering header case, row numbering and A-ADP1, formula/phone CSV injection, Talenta overlaps, ImportRowIssue switch, and CsvUploadPanel/error-map claims.
Limitations: Could not verify ImportIssueSeverity enum casing in components/import.yaml (which also affects A-ADP1 if casing differs from EmployeeImportIssueSeverity), platform/csvimport/formula.go:15, limits.go:19, errors.go:8, table.go:19, upload.go:29, lines 51-53 of import_talenta.go (whether Grade is in columns 33-35), import_parse.go:26 and :91, import_handler.go:47, import_template.go:23, import-step-upload.tsx, csv-upload-panel.tsx past line 30, or companion docs (ui.md, api.md, data.md, flow.md) due to the single-extra-file limit.
```

### Dispositions (slice 3)

- F1 (high): accepted as a documented deviation. No production batch exists (`origin/main` has no `00035`). A legacy staging row can answer `row_number` 1 until it ends (at most 7 days); no client validates the minimum. A-ADP1 and `api.md` say so. The user accepted A-ADP1 at Ready.
- F2 (medium): accepted. Approach B (see slice 1 F1, F2).
- F3 (medium): accepted. `Phone` added to the overlap list: Talenta `Phone` is discarded and `Mobile Phone` maps to `phone`.
- F4 (medium): accepted. The OWASP line is corrected; carriage return added; SOP: `phone` is not a signed column, and the module keeps the BR48 rule around `csvimport.CheckFormula`.
- F5 (medium): accepted. The employee hook maps the four codes with `IMPORT_FILE_ERROR_MESSAGES` inside its own `importErrorMessage`; `importUploadErrorMessage` stays for the Data Master PRD row. The employee keeps its own issue message map; it does not use `COMMON_IMPORT_ISSUE_MESSAGES`.
- F6 (low): accepted. SOP: the Talenta rows are projected to the 27 cells right after `ReadUpload` (S19); `MaxCellBytes` also applies to discarded columns.
- F7 (low): accepted. Citations fixed; `onSelect(null)` and the Talenta fields in `uploadExtra` specified.

## Candidate lessons

- A module header check after `csvimport.Read` loses the platform header sanitization and the check order; a format choice must run at the header line (approach B). Record after the fix is confirmed.
