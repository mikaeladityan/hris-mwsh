# Review: employee-import-platform CODE be r1

- Reviewed commit: `eedc9495` (base `c706f8c5`; track `be` with the contract lock `fa992f46`)
- Stage: CODE (track be), round 1 of cap 5 (Full)
- Reviewer: `codex:gpt-6.2-sol medium (cli, CODEX_HOME=~/.codex)`, `codex exec -s read-only` in the detached review checkout at `eedc9495`; the orchestrator checked HEAD (L359)
- Slices: 8 (diffs without the generated files; s1 381, s2 355, s3 328, s4 222, s5 221, s6 211, s7 345, s8 378 lines)
- Result: REVISE (s1–s7), APPROVED (s8). 13 findings: 9 medium, 4 low. 11 accepted, 2 rejected with evidence.

## Slice 1

```text
Verdict: REVISE
Summary: Ditemukan tiga masalah pada batas ukuran sel, kompatibilitas data lama, dan dokumentasi kontrak API.

Findings:
- id: F1
  severity: medium
  rule: BR60, AC138, S06, AB38
  path: apps/api/internal/platform/csvimport/read.go:83
  evidence: `TrimLeadingSpace = true` membuang spasi sebelum pemeriksaan `MaxCellBytes`. Sel tanpa kutip berisi 4.097 spasi diikuti `Budi` dapat lolos batas 4.096 byte.
  fix: Hitung ukuran sel sebelum pemangkasan spasi dan tambahkan pengujian regresi untuk sel tanpa kutip.

- id: F2
  severity: medium
  rule: BR64, BR68, AC151, A-ADP1
  path: packages/contract/openapi/components/employee.yaml:970
  evidence: Kontrak baru menetapkan `minimum: 2`, sedangkan `import_read.go:232` mengembalikan nomor tersimpan secara langsung. Baris lama bernomor 1 melanggar kontrak baru. Risiko serupa berlaku pada `failed_row_number`.
  fix: Pertahankan `minimum: 1` untuk kompatibilitas data lama dan dokumentasikan penomoran baris untuk unggahan baru.

- id: F3
  severity: low
  rule: BR60, AC138, AB41
  path: packages/contract/openapi/paths/employee.yaml:376
  evidence: Deskripsi operasi menyatakan field multipart yang tidak terdaftar menghasilkan 400 `IMPORT_FILE_INVALID`. AC138 menetapkan 422 `VALIDATION_ERROR`.
  fix: Sesuaikan deskripsi OpenAPI dengan AC138.

Coverage: Pemilihan `Spec.Choose`, normalisasi dan sanitasi header, batas ukuran sel, pemetaan kolom Talenta, pemetaan `ImportRowIssue`, kontrak OpenAPI, serta label dan pengujian frontend dalam excerpt.

Limitations: Implementasi pemeriksaan formula, helper Talenta, rantai middleware, pengujian 401/403, dan konformitas respons aktual belum diperiksa pada slice ini. Tidak ada pengujian yang dijalankan atau file yang diubah.
```

## Slice 2

```text
Verdict: REVISE
Summary: [Certain] Adopsi platform memungkinkan batas ukuran sel BR60 dilewati ketika sel tanpa tanda kutip memiliki spasi di awal.

Findings:
- id: F1
  severity: medium
  rule: BR60, AC138, S06
  path: apps/api/internal/platform/csvimport/read.go:83
  evidence: `rd.TrimLeadingSpace = true` membuang spasi sebelum pemeriksaan `len(rec[i]) > MaxCellBytes` pada baris 110. Sel berisi 4.096 spasi diikuti `A` diterima sebagai satu byte, sehingga tidak menghasilkan 413.
  fix: Periksa ukuran sel sebelum pemangkasan spasi oleh parser CSV. Tambahkan pengujian regresi untuk sel tersebut.

Coverage: Integrasi upload, pemilihan format, pembuangan kolom Talenta, sanitasi header, pemeriksaan formula, template, batas ukuran, dan nomor baris sumber.

Limitations: Kontrak OpenAPI, middleware rute, pengujian 401/403, dan implementasi transaksi lengkap berada di luar excerpt. Pengujian tidak dijalankan.
```

## Slice 3

```text
Verdict: REVISE
Summary: [Certain] Dua assertion pengujian perlu dilengkapi untuk memastikan AC138 dan BR67 terpenuhi.

Findings:
- id: F1
  severity: medium
  rule: AC138
  path: apps/api/internal/modules/employee/import_handler_test.go:344
  evidence: Tidak ada pengujian `company_code` sepanjang 21 karakter yang memastikan respons 422 `VALIDATION_ERROR`.
  fix: Tambahkan kasus tersebut sebelum pemeriksaan jumlah batch.
- id: F2
  severity: low
  rule: BR67
  path: apps/api/internal/modules/employee/import_handler_test.go:366
  evidence: Pengujian hanya memeriksa status 201 sehingga tetap lulus apabila parameter multipart menimpa nilai dari CSV HRIS.
  fix: Gunakan parameter yang berbeda dari isi CSV dan periksa nilai pada staged row.

Coverage: Multipart validation, batas ukuran, kode error, autentikasi 401/403, template BOM dan CRLF, formula injection, aturan telepon, serta nomor baris.

Limitations: Pengujian tidak dijalankan. Implementasi produksi berada di luar cakupan slice ini.
```

## Slice 4

```text
Verdict: REVISE
Summary: [Certain] Pengujian batas ukuran berkas belum memastikan batas tetap 5 MiB sesuai BR60.

Findings:
- id: F1
  severity: low
  rule: BR60, AC47, S06
  path: apps/api/internal/modules/employee/import_parse_test.go:154
  evidence: Ukuran fixture mengikuti `employee.ImportMaxFileBytes`. Jika konstanta berubah menjadi 10 MiB, pengujian tetap lulus. Pesan kegagalan pada baris 161 juga masih menyebut 2 MiB.
  fix: Gunakan konstanta lokal `5 * 1024 * 1024` sebagai batas pengujian dan koreksi pesan kegagalan.

Coverage: Batas ukuran berkas, batas jumlah baris, penomoran baris sumber, format biner, dan validasi header.

Limitations: Pemeriksaan terbatas pada baris 1–220. Pengujian tidak dijalankan.
```

## Slice 5

```text
Verdict: REVISE
Summary: Ditemukan dua celah pengujian yang memungkinkan regresi keamanan lolos tanpa kegagalan tes.

Findings:
- id: F1
  severity: medium
  rule: S22, S26, AB40
  path: apps/api/internal/modules/employee/import_parse_test.go:234
  evidence: Karakter kontrol berada setelah 200 karakter ASCII. Pemotongan menjadi 64 rune sudah membuat tes lulus meskipun sanitasi karakter kontrol dihapus.
  fix: Tambahkan karakter kontrol dalam 64 rune pertama dan gunakan karakter multibyte untuk menguji batas rune.

- id: F2
  severity: medium
  rule: BR60, S06, AB38
  path: apps/api/internal/modules/employee/import_parse_test.go:287
  evidence: Tes hanya menggunakan karakter ASCII tanpa spasi. Implementasi yang memeriksa panjang setelah trim atau menghitung rune sebagai pengganti byte tetap dapat lulus.
  fix: Tambahkan kasus sel 4.097 byte dengan spasi tepi dan karakter multibyte. Pastikan keduanya menghasilkan 413.

Coverage: Validasi header, sanitasi error, batas kolom dan sel, BOM, CRLF, separator, pemetaan kolom, trimming, dan penomoran baris sumber.

Limitations: Review terbatas pada excerpt baris 221–439. Implementasi produksi, kontrak OpenAPI, autentikasi, dan hasil eksekusi tes belum diverifikasi.
```

## Slice 6

```text
Verdict: REVISE
Summary: [Certain] Pengujian mencakup pemilihan spesifikasi, kompatibilitas data lama, dan nomor baris sumber. Terdapat dua celah pengujian pada AC152.

Findings:
- id: F1
  severity: low
  rule: AC152, AB40
  path: apps/api/internal/platform/csvimport/read_test.go:418
  evidence: `strings.Repeat("x", 100)` tidak dapat membedakan pemotongan 64 byte dengan 64 rune.
  fix: Gunakan karakter Unicode multibyte dan periksa bahwa nama dipotong tepat pada 64 rune.

- id: F2
  severity: low
  rule: BR69, AC152
  path: apps/api/internal/platform/csvimport/read_test.go:348
  evidence: Semua nilai kolom A berupa angka biasa. Pengujian tetap lulus jika pengecualian formula spesifikasi terpilih berlaku keliru pada seluruh kolom.
  fix: Tambahkan nilai `+62812` pada kolom A dan pastikan menghasilkan issue `FORMULA_CHARACTER`.

Coverage: Pengujian `Choose`, sanitasi header, pengecualian formula, nomor baris sumber, dan kompatibilitas issue JSON lama.

Limitations: Review terbatas pada excerpt slice 6. Implementasi produksi, route, dan hasil eksekusi pengujian belum diverifikasi.
```

## Slice 7

```text
Verdict: REVISE
Summary: [Certain] Tes baru belum cukup mendeteksi regresi pada pemetaan header dan perlindungan kolom Talenta yang dibuang.

Findings:
- id: F1
  severity: medium
  rule: BR60, S19
  path: apps/api/internal/modules/employee/import_stage_test.go:847
  evidence: Tes hanya mengisi dua dari delapan kolom yang dibuang dan memeriksa data staging. Regresi yang memeriksa formula atau mencatat nilai kolom tersebut ke log masih dapat lolos.
  fix: Isi kedelapan kolom dengan nilai unik berawalan formula. Pastikan tidak ada issue terkait, nilai staging, atau log yang memuat nilai tersebut.

- id: F2
  severity: medium
  rule: AC137, AC139
  path: apps/api/internal/modules/employee/import_stage_test.go:833
  evidence: Tes HRIS hanya memeriksa `company_code` dan `full_name IS NOT NULL`. Tes Talenta pada baris 866 hanya memeriksa status batch dan format sumber. Kesalahan pemetaan kolom opsional dapat lolos pada kedua tes.
  fix: Gunakan fixture header independen dengan nilai yang berbeda untuk setiap kolom. Periksa nilai staging dan status baris secara eksplisit.

Coverage: Asersi pemetaan header, formula, pengecualian nomor telepon, batas jumlah baris, bentuk issue, nomor baris sumber, dan kegagalan publish.

Limitations: Review statis. Tes tidak dijalankan. Implementasi produksi, route, dan perubahan kontrak berada di luar slice ini.
```

## Slice 8

```text
Verdict: APPROVED
Summary: [Certain] Tidak ditemukan regresi pada perubahan pengujian dalam slice 8. Penyesuaian fixture dan ekspektasi nomor baris konsisten dengan BR68.

Findings:
- None.

Coverage: Fixture, publish, positions, decide, archtest, deteksi Talenta, validasi header, dan batas ukuran sel NPWP (AC138).

Limitations: Review statis berdasarkan excerpt. Kode produksi dan hasil eksekusi pengujian tidak diverifikasi dalam slice ini.
```

## Dispositions

| Finding | Severity | Decision | Fix or reason |
|---|---|---|---|
| s1 F1, s2 F1 | medium | rejected | `rd.TrimLeadingSpace = true` (`csvimport/read.go:83`) predates this branch (`git show c706f8c5`). The design records it: the cell size is checked after `TrimLeadingSpace` and before `strings.TrimSpace` (employee README → Adoption: codebase findings, item 4; DESIGN review r2 F2). Leading spaces never reach a stored value, and the 5 MiB file limit bounds the input. A change would alter every platform import, outside this job. |
| s1 F2 | medium | rejected | User decision: A-ADP1 accepts `row_number` and `failed_row_number` 1 for a batch staged before the deploy, until it ends (start bundle 2026-12-24). |
| s1 F3 | low | accepted | `paths/employee.yaml` upload description: an undeclared field, a missing `file` part, or an over-long field answers 422 `VALIDATION_ERROR` from the route validator; a repeated field or a second file answers 400 `IMPORT_FILE_INVALID`. |
| s3 F1 | medium | accepted | Route test: a `company_code` of 21 characters answers 422 `VALIDATION_ERROR`, and no batch exists. |
| s3 F2 | low | accepted | Route test: an HRIS file with `company_code` and `work_arrangement` fields that differ from its cells stages the cell values. |
| s4 F1 | low | accepted | The file size test uses a local `5 * 1024 * 1024` bound, and its failure text says 5 MiB. |
| s5 F1 | medium | accepted | The header sanitizing test puts control characters inside the first 64 runes and uses multibyte runes for the cut. |
| s5 F2 | medium | accepted | Add 413 cases: a cell of 4,097 bytes made of multibyte runes, and a cell over 4,096 bytes because of trailing spaces. |
| s6 F1 | low | accepted | `csvimport/read_test.go`: the 64-rune cut uses multibyte runes. |
| s6 F2 | low | accepted | `csvimport/read_test.go`: `+62812` in a column that the chosen spec does not sign gives `FORMULA_CHARACTER`. |
| s7 F1 | medium | accepted | Talenta stage test: fill all 8 discarded columns with unique formula-prefixed values; assert no issue, no staged value, and no log line holds them (S19). |
| s7 F2 | medium | accepted | HRIS and Talenta stage tests: distinct values per column, and explicit staged values and row states. |

## Lesson candidates

- No new lesson. The accepted findings are test-strength gaps in new tests (one-step fixes); the reviewer rows above record them.
