# Review: employee-import-platform PLAN r1

- Reviewed commit: `5a74a7c6`
- Stage: PLAN, round 1 of cap 5 (Full)
- Reviewer: `codex:gpt-6.2-sol medium (cli, CODEX_HOME=~/.codex)`, `codex exec -s read-only` in the detached review checkout at `5a74a7c6`; the orchestrator checked HEAD (L359)
- Slices: 3 (s1: the whole plan and the module doc rows, 230 lines; s2: plan tasks and backend platform and module code, 337 lines; s3: plan tasks and handler, staging, web, and contract code, 385 lines)
- Result: REVISE (20 medium, 2 low over the three slices). 21 accepted, 1 rejected with evidence. Lessons L607, L608.

## Slice 1

```text
Verdict: REVISE
Summary: The plan covers all 16 employee acceptance criteria and the shared platform AC32. However, one verification cannot pass at its assigned task, track ownership overlaps, and several documented requirements lack explicit verification.

Findings:
- id: F1
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:45
  evidence: T9 requires no production file to import `encoding/csv`. However, `import_template.go:5` imports it, and T10 replaces that writer.
  fix: Move the module-wide `encoding/csv` check to T10.

- id: F2
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:79
  evidence: The contract track owns `import.labels.ts` and `import-step-review.test.tsx` in T4. The FE track modifies those same files in T15 and T16, respectively. This contradicts the ownership assertion at line 113.
  fix: Assign both files to the FE track after an explicit contract-lock ownership hand-off.

- id: F3
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:80
  evidence: T11 and T17 require separate security evidence files under `docs/reviews/`. Neither track has permission to write those paths in the ownership table.
  fix: Add each named security evidence file to its respective track.

- id: F4
  severity: medium
  rule: L246
  path: docs/plans/2026-12-24-employee-import-platform.md:65
  evidence: N1 justifies the temporary API typecheck failure through the single-worktree execution order. That reason supports the L212 deviation, but removing `ResponseEmployeeImportIssue` during the lock is unnecessary for changing the response item reference.
  fix: Retain the registered legacy schema until both tracks finish, then remove it in T19 and regenerate the contract.

- id: F5
  severity: medium
  rule: H06
  path: docs/plans/2026-12-24-employee-import-platform.md:40
  evidence: Employee README line 731 identifies `paths/employee.yaml` as affected. No implementation task explicitly owns changes to that file. T19 only checks its agreement with the API documentation.
  fix: Include the required path specification changes in T4 or record why the existing specification already satisfies the design.

- id: F6
  severity: medium
  rule: S22, S26
  path: docs/plans/2026-12-24-employee-import-platform.md:44
  evidence: T8 verifies truncation to 64 runes. AB40 also requires removal of control characters from refused header names. The verification does not explicitly assert that requirement.
  fix: Add a refused-header case containing control characters and more than 64 runes, and assert the sanitized error detail.

- id: F7
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:44
  evidence: BR69 and import-platform BR28 require `Choose` to receive trimmed header cells exactly once. T8 tests the selected specification, return values, and signed columns without explicitly checking callback arguments or invocation count.
  fix: Verify the callback receives trimmed cells and runs once for a file containing multiple data rows.

- id: F8
  severity: medium
  rule: S06
  path: docs/plans/2026-12-24-employee-import-platform.md:50
  evidence: AB41 requires rejection of repeated declared fields at both the BFF and API boundaries. T14 lists undeclared fields and two files. T9 references AC138, which covers an undeclared field.
  fix: Add repeated `company_code` and multiple-file cases to the respective upload boundary verifications.

- id: F9
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:50
  evidence: BR66 requires both `handleCsvUpload` and `handleCsvDownload`. T14 includes both routes, but its verification describes upload behavior only. The SOP decision at employee README line 865 also requires BFF success status 200 while the API retains 201.
  fix: Verify successful upload status at both boundaries and exercise template download through the authenticated BFF route.

- id: F10
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:71
  evidence: BR68 includes `failed_row_number`. N5 preserves the numbers in directly inserted publish fixtures. Those fixtures cannot demonstrate that a failure from a newly uploaded CSV reports its source line.
  fix: Add a publish-failure test using a CSV with comment or blank lines and assert the persisted `failed_row_number`.

- id: F11
  severity: low
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:46
  evidence: BR62 requires BOM, CRLF, and preservation of the template note and example rows. T10 explicitly verifies BOM and the header line, and modifies an archtest without running that archtest in its task verification.
  fix: Verify the complete template structure and run the affected archtest during T10.

- id: F12
  severity: low
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:49
  evidence: The ownership table requires FE execution after T12. T13 depends only on T6, allowing the task dependency graph to schedule FE before the BE hand-off.
  fix: Add T12 to the dependencies of T13.

Coverage: Checked BR60–BR69, AC137–AC152, AB38–AB41, clarification A-ADP1, the SOP decisions, import-platform BR28 and AC32, task skills, ownership, dependencies, security coverage, contract compatibility, and the recorded lock deviations. All acceptance criteria have task references. The contract lock excludes API module source, records depend on both tracks, and QA follows the records. L111, L566, L174/L121, and L230 have corresponding plan provisions.

Limitations: Reviewed the supplied excerpt and read `import_template.go` to confirm F1. Existing test implementations, generated contracts, and draft-lock typecheck results were not independently inspected. No files were changed and no tests or Git commands were run.
```

## Slice 2

```text
Verdict: REVISE
Summary: Alasan deviasi N1 dapat diterima untuk eksekusi serial dalam satu worktree. Namun, daftar caller dan verifikasi per task masih memiliki lima kekurangan.

Findings:
- id: F1
  severity: medium
  rule: L566
  path: docs/plans/2026-12-24-employee-import-platform.md:65
  evidence: `import_read_test.go:311` membandingkan `Issues[0].Column` dengan `contract.EmployeeImportColumnFullName`. Perubahan menjadi kolom nullable memengaruhi assertion ini. N1 belum mencatat caller tersebut.
  fix: Tambahkan caller pengujian tersebut ke N1.

- id: F2
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:43
  evidence: Filter `-run 'ImportRow'` melewatkan `TestImportReadRowsMaskTheNikAndFilterByTab` di `import_read_test.go:268`. Pengujian ini memeriksa issue pada baris 310–312.
  fix: Perluas filter menjadi `-run 'ImportRow|ImportReadRows'`.

- id: F3
  severity: medium
  rule: L174, L121
  path: docs/plans/2026-12-24-employee-import-platform.md:71
  evidence: N5 melewatkan `import_read_test.go:323`, yang mengharapkan `page2.Items[0].RowNumber != 2`. Setelah adopsi nomor baris sumber, ekspektasinya menjadi 3.
  fix: Tambahkan baris 323 ke daftar assertion T9.

- id: F4
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:45
  evidence: T9 mengharapkan pencarian `encoding/csv` tidak menghasilkan file. `import_template.go:37` masih menggunakan `csv.NewWriter` sampai T10.
  fix: Pindahkan pemeriksaan penghapusan `encoding/csv` ke T10.

- id: F5
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:46
  evidence: T10 mengubah `internal/archtest/import_columns_test.go:76`, tetapi perintah pengujiannya hanya mencakup `./internal/modules/employee/...`.
  fix: Tambahkan `go test -race -count=1 ./internal/archtest/...` pada verifikasi T10.

Coverage: N1–N4, cakupan file dan verifikasi T7–T10, serta assertion N5 dalam `import_read_test.go`. N2 dan N4 sesuai dengan implementasi dalam cuplikan.

Limitations: Pemeriksaan menggunakan cuplikan dan satu file tambahan, `import_read_test.go`. Caller di luar materi tersebut dan hasil typecheck draft lock belum diverifikasi secara independen. Tidak ada file yang diubah atau pengujian yang dijalankan.
```

## Slice 3

```text
Verdict: REVISE
Summary: [Certain] Terdapat tiga ketidaksesuaian pada tipe kontrak, kompatibilitas nomor baris, dan penerapan batas jumlah baris. Alasan deviasi L212 dan L246 dapat diterima untuk eksekusi berurutan dalam satu worktree.

Findings:
- id: F1
  severity: medium
  rule: L566
  path: docs/plans/2026-12-24-employee-import-platform.md:52
  evidence: `import.yaml:22–23` mendefinisikan `code` sebagai `string`. Registrasi enum pada T4 tidak mempersempit tipe tersebut. `import.labels.ts:108–112` menyebabkan `ImportIssueCode` berubah menjadi `string` dan pemeriksaan kelengkapan enum hilang. Selain itu, pemeriksaan `null` pada `column` belum cukup untuk mengakses `Record<ImportColumnKey, string>`.
  fix: Masukkan perubahan tipe map berdasarkan enum terdaftar dan validasi key `code` serta `column` ke T4. Perbarui N1.

- id: F2
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:40
  evidence: Kontrak saat ini mengizinkan `row_number` bernilai 1 (`employee.yaml:981`). T4 mengubah minimum menjadi 2, sedangkan T9 baru mengubah penomoran saat staging. N5 mempertahankan nomor fixture yang dimasukkan langsung. Batch lama dengan nomor baris 1 dapat menghasilkan respons yang melanggar kontrak baru.
  fix: Tetapkan penanganan nomor baris batch lama dan tambahkan verifikasi respons untuk batch tersebut.

- id: F3
  severity: medium
  rule: "-"
  path: docs/plans/2026-12-24-employee-import-platform.md:67
  evidence: `import_stage.go:304–307` membaca batas jumlah baris dari Settings dalam transaksi. Baris 320 menerapkan batas tersebut melalui `ParseImportFile`. N3 memindahkan parsing sebelum `StageImport` tanpa menentukan mekanisme penerapan batas dinamis tersebut.
  fix: Tambahkan pemeriksaan jumlah baris terhadap batas Settings dalam T9 beserta pengujian batas dan batas ditambah satu.

Coverage: N1, N3, N5, T4, dan T13–T16. Kelima fixture pada N1 cocok dengan excerpt. T13 mencantumkan pemeriksaan kompatibilitas caller lama. T16 mencantumkan pemeriksaan Elements sesuai L230.

Limitations: Daftar lengkap caller Go, nilai fixture N5, hasil generator, hasil typecheck, dan perilaku route T14 tidak dapat diverifikasi dari excerpt. Satu file tambahan dibaca, yaitu `import.labels.ts`. Tidak ada file yang diubah.
```

## Dispositions

| Finding | Severity | Decision | Fix or reason |
|---|---|---|---|
| s1 F1, s2 F4 | medium | accepted | The `encoding/csv` absence check moves from T9 to T10, which removes the last writer; a positive control on `csvimport` is added. |
| s1 F2 | medium | accepted | Ownership: the two T4 web caller files belong to `contract` only in T4, then to `fe`. |
| s1 F3 | medium | accepted | Each security evidence file is in the `May write` cell of its track. |
| s1 F4 | medium | rejected | Keeping `ResponseEmployeeImportIssue` removes no error: the item swap breaks the same two Go lines (`import_read.go:220`, `:222`, draft lock typecheck), and no web file names the schema (`rg` 2026-12-24). N1 records it. |
| s1 F5 | medium | accepted | T4 updates the upload and template descriptions in `paths/employee.yaml`. |
| s1 F6 | medium | accepted | T8 adds a refused header with control characters and more than 64 runes. |
| s1 F7 | medium | accepted | T8 asserts trimmed cells and one call of `Choose` for three data rows. |
| s1 F8 | medium | accepted | T9 (API) and T14 (BFF) add a repeated `company_code` and a second file. |
| s1 F9 | medium | accepted | T14 asserts BFF 200 on API 201 and the template route with and without a session. |
| s1 F10 | medium | accepted | T9 adds a publish failure of an uploaded file with comment and blank lines. |
| s1 F11, s2 F5 | low, medium | accepted | T10 asserts the full template structure and runs `./internal/archtest/...`. |
| s1 F12 | low | accepted | T13 depends on T6 and T12. |
| s2 F1 | medium | accepted | N1 lists `import_read_test.go:311`; T7 fixes it. |
| s2 F2 | medium | accepted | T7 also runs `-run 'ImportReadRows'`, as a second command (no pipe in a table cell, L159). |
| s2 F3 | medium | accepted | N5 lists `import_read_test.go:323`. |
| s3 F1 | medium | accepted | T4 derives `ImportIssueCode` from the registered enum through `contract-types.ts` and guards `column`; N1 records it. Lesson L608. |
| s3 F2 | medium | accepted | The route tests check responses against the spec (`dbtest.ValidateResponses`). T9 numbers the direct fixture rows by source line and updates the tests that select them; N1 records the red window T4 to T9. Lesson L607. |
| s3 F3 | medium | accepted | N3: T9 moves the `employee.import.max_rows` read from `import_stage.go:304` to the handler before `ReadUpload`; T9 tests the limit and one above it. |
