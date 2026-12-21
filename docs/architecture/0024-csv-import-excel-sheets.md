# 0024 CSV import from Excel and Google Sheets

Status: Accepted (2026-12-02, records task T17; proposed 2026-12-02, branch `bugfix/csv-excel-sheets-compat`; plan
`docs/plans/2026-12-02-csv-excel-sheets-compat.md`).
Module docs: none for the parser (platform change). Delta in
`docs/modules/warehouse/stock-opname/api.md` → Count CSV. Requirements: the plan → `## Discovery`
(BR1–BR9, AC1–AC17, AB1–AB4).
ADR number: 0021–0023 exist on `origin/staging`; this ADR takes 0024 to avoid a clash at merge.

## Context

- Eight CSV imports read uploads through `GetUploadedFile` (`apps/api/src/lib/get.file.ts:15`).
  Seven parse with `ParseCSV` (`apps/api/src/lib/csv.ts:6`); FG recipe has its own csv-parse call
  (`apps/api/src/modules/application/forecast/recipe/import/import-parse.shared.ts:26`).
- `ParseCSV` knows only the comma delimiter and UTF-8 or UTF-16LE. Excel with the Indonesian
  regional setting writes `;`, and its plain "CSV (Comma delimited)" option writes Windows-1252.
- The MIME allowlist (`get.file.ts:6`) misses `application/vnd.ms-excel`, which Windows browsers
  send for `.csv` when Excel is installed. Correction found in T8 (2026-12-02): Bun 1.4.5
  `Request.formData()` sets `File.type` from the file extension and ignores the part type, so a
  `.csv` upload arrives as `text/csv` on this runtime. The widened list matters only for a file with
  the `.xls` extension, which §5 refuses by its signature.
- `sanitizeNumber` (`packages/shared/src/lib/sanitize-number.ts:5`) deletes every comma, so `1,5`
  becomes 15. Invalid text in an optional numeric column becomes `undefined`, and the schema
  default (0) hides the error.
- Zod 4 `z.preprocess` gets a context: `ctx.addIssue(...)` plus `return z.NEVER` gives exactly one
  issue, also for an optional inner schema (probe 2026-12-02).

## Decision

### 1. Decode before parse (`src/lib/csv.ts`)

One internal step turns the upload into UTF-8 text before csv-parse sees it (BR2):

| Bytes | Read as |
|---|---|
| `FF FE` at the start | UTF-16LE |
| Valid UTF-8 (`TextDecoder("utf-8", { fatal: true })`), with or without BOM | UTF-8 |
| Anything else | Windows-1252 (`TextDecoder("windows-1252")`) |

The BOM is removed. csv-parse gets the UTF-8 re-encoded buffer, so the source-row counting of
`ParseCSV` works on one encoding.

Record limit (AB4): `max_record_size` stays 100 KiB (`csv.ts:4`) and csv-parse applies it to the
re-encoded UTF-8 buffer, never to the uploaded bytes. A Windows-1252 byte of `0x80`–`0xFF` grows
to 2 or 3 UTF-8 bytes, so a record can pass the upload size and still fail this limit. Example: a
record of 40,000 `€` is 40,000 bytes in Windows-1252 and 120,000 bytes in UTF-8, so it is refused
(400, §3). The 10 MB upload limit (`get.file.ts:5`) still applies to the uploaded bytes.

### 2. Detect the delimiter from the header record (BR1, AB1)

The header is the first CSV record of the decoded text, not the first physical line:

1. Skip empty lines (only spaces, CR, or LF) before the header.
2. Scan from there with the CSV quote rule: a `"` toggles the quoted state, and `""` inside quotes
   is one literal quote. The record ends at the first CR or LF outside quotes, so a quoted header
   cell with a line break stays in the header record.
3. Count `,` and `;` outside quotes in that record.

`;` wins only when its count is greater; otherwise `,`. The whole file uses that one delimiter, so a
comma in a `;` file stays text (AC3). Tab-separated files stay out of scope.

### 3. Malformed CSV is 400 (BR7)

`ParseCSV` catches the csv-parse error and throws
`BadRequestError("Format CSV tidak valid", "INVALID_CSV_FORMAT")`. Callers that already catch and
throw their own message (FG and RM issuance, stock opname count) keep their message and status.

### 4. Export the decode and the delimiter for FG recipe

`src/lib/csv.ts` exports one helper that returns the decoded UTF-8 buffer and the delimiter. The
FG recipe parser passes both to its own csv-parse call and keeps `trim: false` and its error
messages. One decoder, one detection rule, two callers.

### 5. Upload gate (`src/lib/get.file.ts`)

- Add `application/vnd.ms-excel` to `ALLOWED_CSV_MIME` (BR3). Other types keep the current 400
  (AC7).
- After the size check, refuse a file that starts with the ZIP signature `50 4B 03 04` with
  `BadRequestError("File Excel (.xlsx) tidak didukung. Simpan sebagai CSV.", "XLSX_NOT_SUPPORTED")`
  (BR9). Every CSV import passes this gate, so one check covers all eight (AC17).
- Refuse the OLE2 signature `D0 CF 11 E0 A1 B1 1A E1` (a legacy `.xls`) with the same error
  (security finding T11 F-02).
- Each CSV import `POST /preview` route has a `bodyLimit` of 10 MB + 1 MiB, so a chunked body
  cannot grow before `GetUploadedFile` checks its size (security finding T11 F-01, S06).

### 6. One number rule in `@hris/shared` (BR4, BR5, BR8)

A new pure function `parseCsvNumber(text)` in `packages/shared/src/lib/csv-number.ts` reads one cell
and returns `{ ok: true, value }` (value `undefined` for an empty cell) or
`{ ok: false, reason: "invalid" | "ambiguous" }`. It is exported so that an import with its own
scale rule (for example S7d, §8) reuses the separator rule:

1. Trim the cell. Empty → no value.
2. Accept `^[+-]?(\d+|\d*[.,]\d+)$` only: one optional sign, digits, at most one separator,
   no space inside. Anything else → `invalid`.
3. Ambiguous when the integer part has 1–3 digits, does not start with `0`, and exactly 3 digits
   follow the separator (`1,500`, `10.000`, `-999,999`) → `ambiguous`. `0,125` and `1000,500`
   are not ambiguous.
4. Otherwise replace `,` with `.` and return the finite number.

`sanitizeNumber` keeps its name and its callers (FG, RM, FG issuance, RM issuance import
schemas). It becomes `(value, ctx)`: on `invalid` or `ambiguous` it adds one issue with the
message below and returns `z.NEVER`. So an optional column no longer hides bad text behind its
default. `isAmbiguousNumberText` (`packages/shared/src/lib/ambiguous-number.ts`) has no production
caller and a different rule; it stays untouched (Coding guidelines 6: mention, do not delete).

| Result | Row message (Indonesian UI text) |
|---|---|
| `invalid` | `Angka '<cell>' tidak valid. Pakai koma atau titik untuk desimal, tanpa pemisah ribuan (contoh: 10000 atau 1,5).` |
| `ambiguous` | `Angka '<cell>' ambigu. Tulis <integer reading> atau <decimal reading>.` (for `10.000`: `Tulis 10000 atau 10.`) |

FG recipe QUANTITY (`packages/shared/src/forecast/recipe/import/import.schema.ts:42`) and the
stock opname `counted_qty` (`count-csv.utils.ts:64`) use the same function. Each keeps its own
range and decimal limits (6 decimals for recipe; BR12 of stock opname).

Consequence: text such as `abc` in an optional numeric column was silently 0. It is now a row
error. English thousands (`10,000`, `1,250.50`) were accepted; they are now refused (BR5, BR8).
CSV exports write plain numbers (`10000`, `1.5`), so an export → import round trip passes, with one
exception: a value with exactly 3 decimals and an integer part of 1–999 (`1.125`) is ambiguous by
BR8 and is refused, also when the ERP export wrote it. The user writes `1,1250` or `1.1250`. On
2026-12-02 the development database had 0 such recipe quantities among 1,282 (all 63 values with
3 or more decimals start with `0`).

### 7. CSV rules note on every import screen (BR6)

One shared component, `CsvRulesAlert`, renders a shadcn `Alert` (info, DS-M01: page-level
information). It is placed in the upload area of each import screen, above the file control,
visible before a file is chosen (AC15). Text (approved 2026-12-02, Q3):

```text
Aturan file CSV
• Pemisah kolom: koma (,) atau titik koma (;).
• Desimal: koma atau titik, contoh 1,5 = 1.5.
• Tanpa pemisah ribuan: tulis 10000.
• 1,500 atau 10.000 ditolak karena ambigu. Tulis 1500 atau 1,5.
• Simpan dari Excel atau Google Sheets sebagai CSV, bukan .xlsx.
```

| Screen | Route | Upload area |
|---|---|---|
| Supplier import | `/suppliers/import` | `features/suppliers/import/components/index.tsx` |
| Fragrance supplier import | `/suppliers/fragrance/import` | `features/suppliers/fragrance/import/components/index.tsx` |
| FG import | `/inventory/fg/import` | `features/inventory/fg/import/components/sections/upload-section.tsx` |
| RM import | `/inventory/rm/import` | `features/inventory/rm/import/components/index.tsx` |
| FG issuance import | `/inventory/issuance/fg/import` | `features/inventory/issuance/fg/import/components/upload-panel.tsx` |
| RM issuance import | `/inventory/issuance/rm/import` | `features/inventory/issuance/rm/import/components/upload-panel.tsx` |
| Stock opname count upload | dialog on the opname detail | `features/warehouse/stock-opname/components/detail/upload-dialog.tsx` |
| FG recipe import | `/forecast/recipe/import` | `features/forecast/recipe/import/components/sections/upload-section.tsx` |

Elements: the Alert shows static text only. It has no action, no endpoint, and no permission
key; each screen keeps its current guard. No screen flow changes.

### 8. Merge with S7d (`feature/item-stock-opening-import`, base `staging`)

This section is a downstream integration note, not a task of this plan. S7d (merge `f14f71edd`,
not on `main`) changes the same parser. Facts from its session, 2026-12-02:

- `ParseCSV(buffer, onRecord?, options?)` with `ParseCsvOptions { delimiter?, maxRecords? }`,
  `CsvRecordLimitError`, and `DetectCsvDelimiter(buffer, allowed)` in `apps/api/src/lib/csv.ts`.
  `maxRecords` stops csv-parse at header + cap (S22: 5 MiB of commas was 2.6M records).
- `parseItemStockImportQty(itemType, text)` in
  `packages/shared/src/warehouse/item-stock/import/import-qty.ts`: the same separator rule, plus a
  scale per item type (FG whole numbers, RM at most 2 decimals).
- The S7d import page shows its own format help text.
- Later on 2026-12-02 the user chose that S7d builds the shared primitives of this ADR now, at the
  names and paths of §1–§7, and wires them only into the S7d import. The eight imports of this
  ADR stay for this branch. Both branches then add `csv-number.ts` and `csv-rules-alert.tsx`.

This branch does not add `maxRecords` or `DetectCsvDelimiter`: `main` has no caller (Coding
guidelines 5). Before its first contract, `be`, or `fe` commit, this branch copies the content of
each shared file that S7d already committed (same text, so the second merge has no add/add
conflict). Owner of the merge: the branch that merges second into `staging`, or the back-merge of
`main` into `staging`, whichever comes later; its CODE review checks these rules:

1. Keep `ParseCsvOptions`, `maxRecords`, and `CsvRecordLimitError` from S7d.
2. Decode first (§1) for every call, also when `options.delimiter` is set.
3. `options.delimiter` set → use it. Not set → detect it (§2), not a fixed comma.
4. `DetectCsvDelimiter` reads the decoded text of §1, so a Windows-1252 header works.
5. `parseItemStockImportQty` keeps its scale check and calls `parseCsvNumber` for the separator
   rule. Its own messages for scale errors stay.
6. The S7d import page adds `CsvRulesAlert` above its own header help text.
7. Both branches use the same names (agreed with S7d 2026-12-02): `DecodeCsv(buffer): string` and
   `DetectCsvDelimiter(text): "," | ";"` in `csv.ts`; `parseCsvNumber` and `csvNumberMessage` in
   `packages/shared/src/lib/csv-number.ts` (text of commit `2026a8d07`).
8. S7d has an opt-in `GetUploadedFile(..., { excelCompat })`. At the merge, drop the option: the §5
   gate applies to every CSV upload.
9. `parseCsvNumber` refuses a non-finite value as `invalid`; an import that needs its own cause
   (S7d `TOO_LARGE`) checks its range in its own parser.
10. `csv.ts` also exports `TrackCsvSourceRows(utf8)`, the source-row counter that `ParseCSV` and the
    FG recipe parser share (text of commit `a3dbef18e`). Keep it at the merge.

Resolved 2026-12-02 on `chore/back-merge-csv-compat` (main after #672 into staging after #671): `ParseCSV(buffer,
onRecord?, options?)` decodes every call, uses `options.delimiter` when set and detects it otherwise, keeps
`maxRecords` and `CsvRecordLimitError`, and counts rows with `TrackCsvSourceRows`. `GetUploadedFile` has no
`excelCompat` option: the item stock import controller calls it like every other CSV import. The shared
`csv-number.ts` and `csv-rules-alert.tsx` were byte-equal on both sides. Main lessons L371–L374 became L402–L405.

## Alternatives rejected

| Option | Reason |
|---|---|
| csv-parse with `delimiter: [",", ";"]` | Splits on both characters in one file; an unquoted `;` in a Google Sheets address cell would split a column |
| Number rule per importer | Eight copies of one rule; the copies drift (DRY, `AGENTS.md` Coding guidelines 3) |
| Read `.xlsx` with ExcelJS | Out of scope (non-goal); a new upload format needs its own design |
| Accept any MIME and check only the extension | Wider than needed; one more allowed type fixes the observed case |

## Consequences

- One parser and one number rule serve all eight imports; a new import gets them for free.
- `@hris/shared` changes behavior, not shape: no DTO field changes, so no frontend type change.
- Users who typed English thousands separators must change their files; the screen note and the
  row message say how.
- `packages/shared/src/inventory/fg/issuance/import/import.schema.ts` is not imported by any
  module (the only hit is the route string `/inventory/fg/issuance/import` in a sidebar test). It follows the new `sanitizeNumber` automatically; its removal
  is out of scope.
