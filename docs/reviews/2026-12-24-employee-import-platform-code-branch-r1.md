# Review: employee-import-platform CODE branch r1

- Reviewed commit: `b0be2813` (base `cfcd6303`; whole branch after the records commit)
- Stage: CODE (whole branch), round 1 of cap 5
- Reviewer: `codex:gpt-6.2-sol medium (cli, CODEX_HOME=~/.codex)`, `codex exec -s read-only` in the detached review checkout at `b0be2813`
- Slices: 3 (x1: contract against the Go handler and row mapping, 265 lines; x2: web consumers, 268 lines; x3: docs and PRD delta since the approval, 198 lines)
- Result: REVISE (6 low). 5 accepted, 1 rejected with evidence.

## Slice x1

```text
Verdict: REVISE
Summary: The row issue mapping aligns with the shared wire contract. One minor discrepancy remains in the documented error response.

Findings:
- id: F1
  severity: low
  rule: BR61
  path: packages/contract/openapi/paths/employee.yaml:381
  evidence: The description promises both `details.detail` and `details.line`. However, `csvimport/errors.go:21–29` includes these fields conditionally and can omit `details` entirely.
  fix: Document both error detail fields as optional.

Coverage: OpenAPI field names, types, minimums, enums, handler mappings, error statuses, error details, and TypeScript contract aliases against BR60–BR69.

Limitations: Reviewed the supplied excerpt and two supporting files. Generated types, parser internals, BFF implementation, and test execution were outside this slice.
```

## Slice x2

```text
Verdict: REVISE
Summary: [Certain] Normalisasi respons API 201 menjadi BFF 200 sudah sesuai. Masih ada perbedaan kode kesalahan untuk multipart yang tidak valid.

Findings:
- id: F1
  severity: low
  rule: "-"
  path: apps/web/src/lib/import-file-route.server.ts:72
  evidence: OpenAPI `paths/employee.yaml:377-378` menetapkan `400 IMPORT_FILE_INVALID` untuk field berulang atau file kedua. Handler BFF pada baris 72 dan 80 mengembalikan 400 tanpa kode tersebut.
  fix: Kembalikan kode `IMPORT_FILE_INVALID` khusus untuk field berulang dan file kedua.

Coverage: Pemetaan label issue, deklarasi field multipart, status respons BFF, kode kesalahan, layanan upload, serta streaming template dan kredensial.

Limitations: Pemeriksaan statis berdasarkan cuplikan dan dua berkas pendukung. Implementasi internal `uploadCsv`, pengujian, dan riwayat review tidak diperiksa.
```

## Slice x3

```text
Verdict: REVISE
Summary: [Certain] Terdapat empat ketidakkonsistenan dokumentasi tingkat rendah. Koreksi AC138, AB41, jumlah kolom Talenta, dan label "Mode Kerja" sudah selaras.

Findings:
- id: F1
  severity: low
  rule: "-"
  path: docs/modules/employee/api.md:269
  evidence: Status perubahan kontrak sudah `implemented`, tetapi kolom Plan masih mencantumkan `planned`.
  fix: Perbarui status pada kolom Plan menjadi `implemented`.
- id: F2
  severity: low
  rule: BR60, AC138
  path: docs/modules/employee/README.md:857
  evidence: Frasa "the 12 discarded columns never reach a check" bertentangan dengan AC138, yang menguji batas ukuran sel NPWP sebelum kolom dibuang.
  fix: Gunakan "never reach a module-level check, log line, or staged row".
- id: F3
  severity: low
  rule: BR65
  path: docs/modules/import-platform/README.md:85
  evidence: BR23 menyatakan employee mempertahankan wizard sendiri sampai mengadopsi platform. BR65 menetapkan adopsi komponen bersama dengan tetap mempertahankan bagian wizard employee.
  fix: Sesuaikan BR23 dengan cakupan adopsi BR65.
- id: F4
  severity: low
  rule: "-"
  path: docs/modules/employee/api.md:249
  evidence: Referensi cakupan adopsi adalah "BR60 to BR68", padahal tabel API juga mencakup BR69 (`Spec.Choose`).
  fix: Ubah referensi menjadi "BR60 to BR69".

Coverage: Delta dokumentasi employee, import-platform, PRD, BR60–BR69, AC137–AC152, dan AB38–AB41.

Limitations: Review terbatas pada excerpt serta pembacaan `employee/api.md` dan `employee/flow.md`. Kode, pengujian, dan commit tidak diverifikasi ulang.
```

## Dispositions

| Finding | Severity | Decision | Fix or reason |
|---|---|---|---|
| x1 F1 | low | accepted | `paths/employee.yaml` upload description: `details.detail` and `details.line` are optional; the line only when known. Regenerated. |
| x2 F1 | low | rejected | The spec documents the API: a repeated field or a second file that reaches the API answers 400 `IMPORT_FILE_INVALID` (`ReadUpload`, Go route tests). The BFF refuses the same input earlier with 400 through the shared helper of every import (BR66, `lib/import-file-route.server.ts:72`, `:80`); its codes are the accepted shared codes (CODE fe r1, s2 F1). |
| x3 F1 | low | accepted | `api.md` Contract changes row: plan column `implemented`. |
| x3 F2 | low | accepted | README SOP row: "never reach a module-level check, a log line, or a staged row (the platform size check of `Read` still applies, AC138)". |
| x3 F3 | low | accepted | import-platform BR23: the employee import keeps its own wizard and adopts only the reader, the template writer, the issue shape, and the upload parts (BR20, employee BR65). |
| x3 F4 | low | accepted | `api.md` Platform adoption intro: BR60 to BR69. |

All findings are low; the fixes are text only (one spec description, regenerated). Round 2 reviews the fix delta.
