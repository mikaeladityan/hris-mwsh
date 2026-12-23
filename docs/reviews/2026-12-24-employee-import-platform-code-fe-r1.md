# Review: employee-import-platform CODE fe r1

- Reviewed commit: `6195317d` (base `122a343f`; track `fe`)
- Stage: CODE (track fe), round 1 of cap 5 (Full)
- Reviewer: `codex:gpt-6.2-sol medium (cli, CODEX_HOME=~/.codex)`, `codex exec -s read-only` in the detached review checkout at `6195317d`
- Slices: 4 (s1 340, s2 364, s3 354, s4 398 lines)
- Result: REVISE (all 4). 12 findings (8 medium, 4 low): 7 accepted, 5 rejected with evidence.

## Slice 1

```text
Verdict: REVISE
Summary: **[Certain]** Deteksi Talenta melalui respons API tidak bertahan ketika percobaan unggah berikutnya menghasilkan error berbeda.

Findings:
- id: F1
  severity: medium
  rule: BR45, BR65
  path: apps/web/src/features/employee/import/components/import-step-upload.tsx:80
  evidence: Jika deteksi lokal gagal, respons `IMPORT_PARAMETERS_REQUIRED` menampilkan kedua field Talenta. Setelah pengguna mengisi keduanya dan percobaan berikutnya menerima 429, kedua field menghilang. Unggahan selanjutnya kembali mengirim `params: undefined` pada baris 102.
  fix: Simpan hasil deteksi Talenta dari respons API dalam state `isTalenta`. Reset state tersebut ketika pengguna mengganti berkas.

Coverage: Komponen unggah, pemilihan berkas, kondisi tombol, pemetaan error, tipe mutation, tampilan nomor baris, serta pemeriksaan keamanan pada helper BFF.

Limitations: Implementasi route BFF employee, isi lengkap peta error, dan pengujian AC141, AC146, AC147, serta AC150 belum diperiksa. Tidak menjalankan pengujian atau mengubah berkas.
```

## Slice 2

```text
Verdict: REVISE
Summary: [Certain] Migrasi ke helper BFF mengubah kode kesalahan berkas dan menghilangkan validasi parameter Talenta yang sebelumnya berlaku.

Findings:
- id: F1
  severity: medium
  rule: BR61, AC140, AC141
  path: apps/web/src/lib/import-file-route.server.ts:57
  evidence: Helper mengembalikan `PAYLOAD_TOO_LARGE`, `FILE_TOO_LARGE`, dan `UNSUPPORTED_FILE_TYPE` pada baris 57, 81, dan 82. Ketiganya tidak cocok dengan kode dalam `IMPORT_FILE_ERROR_MESSAGES`. Berkas berukuran 6 MiB tidak menghasilkan `IMPORT_FILE_TOO_LARGE`.
  fix: Tambahkan konfigurasi kode kesalahan pada `CsvUploadRule` agar rute employee menggunakan kode sesuai BR61.

- id: F2
  severity: medium
  rule: BR67
  path: apps/web/src/features/employee/import/import-file-route.server.ts:20
  evidence: Implementasi sebelumnya menolak berkas kosong, memangkas spasi parameter Talenta, serta membatasi `company_code` hingga 20 karakter dan `work_arrangement` hingga 100 karakter. Helper bersama menerima parameter hingga 2.048 byte dan meneruskannya tanpa normalisasi. Berkas CSV kosong juga diteruskan ke API.
  fix: Tambahkan aturan validasi dan normalisasi khusus employee pada helper bersama untuk mempertahankan perilaku tersebut.

Coverage: Properti panel, pemetaan pesan, rute BFF, CSRF, sesi, validasi multipart, layanan unggahan, dan mutation hook.

Limitations: Pengujian otomatis, implementasi wizard, dan suite regresi AC150 tidak tersedia dalam excerpt. Tidak ada berkas yang diubah.
```

## Slice 3

```text
Verdict: REVISE
Summary: **[Certain]** Tes BFF mengubah atau menghapus beberapa ekspektasi yang masih dilindungi BR61 dan BR67. Implementasi mengonfirmasi regresi tersebut.

Findings:
- id: F1
  severity: medium
  rule: BR61, AC140, AC141
  path: apps/web/src/lib/import-file-route.server.ts:81
  evidence: BFF mengembalikan `FILE_TOO_LARGE`, `PAYLOAD_TOO_LARGE`, dan `UNSUPPORTED_FILE_TYPE`. BR61 menetapkan `IMPORT_FILE_TOO_LARGE` dan `IMPORT_FILE_INVALID`. Tes baru menerima kode yang berbeda dari kontrak employee.
  fix: Pertahankan kode error employee melalui konfigurasi handler bersama dan pulihkan ekspektasi tes.

- id: F2
  severity: medium
  rule: BR67
  path: apps/web/src/lib/import-file-route.server.ts:78
  evidence: Handler meneruskan berkas berukuran nol ke API. Tes sebelumnya memastikan penolakan 400 `IMPORT_FILE_INVALID` tanpa panggilan API. Skenario tersebut dihapus.
  fix: Pulihkan validasi berkas kosong dan tes penolakannya.

- id: F3
  severity: medium
  rule: BR67
  path: apps/web/src/lib/import-file-route.server.ts:73
  evidence: Tes lama menolak `company_code` sepanjang 21 karakter. Tes baru hanya menolak 2.049 byte. Handler juga meneruskan nilai tanpa trim dan menyertakan field kosong, sedangkan tes lama memastikan normalisasi dan penghapusan field kosong.
  fix: Pertahankan validasi dan normalisasi parameter employee melalui konfigurasi handler bersama. Pulihkan tes sebelumnya.

- id: F4
  severity: low
  rule: AC147
  path: apps/web/src/test/employee/import/import-file-route.server.test.ts:14
  evidence: Tes mendefinisikan sendiri `handleImportUpload` dan `handleImportTemplate`. Tes tetap lulus jika route produksi menggunakan handler atau konfigurasi yang salah.
  fix: Uji handler produksi yang digunakan langsung oleh route BFF dengan dependensi yang dapat diinjeksi.

Coverage: Perubahan tes `CsvUploadPanel`, pesan error bersama, BFF upload dan download, serta import service. Pemeriksaan tambahan mencakup validasi field, berkas, CSRF, dan session pada handler BFF.

Limitations: Verifikasi statis berdasarkan excerpt dan dua file implementasi. Tes tidak dijalankan. Cakupan UI employee untuk AC141 dan AC146, regresi modul lain untuk AC150, serta tes pengganti `downloadTemplate` belum dapat dipastikan.
```

## Slice 4

```text
Verdict: REVISE
Summary: [Certain] Pengujian AC146 belum membuktikan bahwa unggahan Talenta dapat dilanjutkan setelah kedua parameter diisi. Beberapa pengujian lain belum mencakup perubahan state yang diklaim.

Findings:
- id: F1
  severity: medium
  rule: AC146, BR65
  path: apps/web/src/test/employee/import/import-step-upload.test.tsx:225
  evidence: Pengujian "until both fields are set" hanya memeriksa tombol saat kedua parameter kosong. Tombol yang selalu disabled akan lolos.
  fix: Isi kedua parameter secara bertahap, periksa status tombol, lalu verifikasi parameter yang dikirim saat unggahan.

- id: F2
  severity: medium
  rule: AC141, AC146
  path: apps/web/src/test/employee/import/import-step-upload.test.tsx:289
  evidence: Pengujian menetapkan `mocks.uploadError` sebelum memilih berkas. Pengujian `IMPORT_PARAMETERS_REQUIRED` juga menetapkan error sebelum render. Keduanya belum membuktikan perilaku setelah unggahan gagal.
  fix: Simulasikan kegagalan setelah pengguna memilih dan mengunggah berkas. Periksa bahwa berkas tetap terpilih dan parameter Talenta muncul ketika diperlukan.

- id: F3
  severity: low
  rule: BR61
  path: apps/web/src/test/employee/import/use.import-form.test.tsx:56
  evidence: `Object.entries(IMPORT_FILE_ERROR_MESSAGES)` menggunakan implementasi sebagai sumber kasus dan hasil yang diharapkan. Penghapusan `IMPORT_ROW_LIMIT` dari map otomatis menghapus kasus pengujiannya.
  fix: Tetapkan empat kode dan teks yang diharapkan secara eksplisit dalam pengujian.

- id: F4
  severity: low
  rule: BR67, AC148
  path: apps/web/src/test/employee/import/import-step-upload.test.tsx:133
  evidence: Assertion lama mengenai petunjuk baris komentar `#` dihapus. Pengujian pengganti hanya memeriksa catatan Talenta dan pemindahan informasi batas ukuran.
  fix: Pertahankan assertion bahwa petunjuk baris komentar `#` ditampilkan.

- id: F5
  severity: low
  rule: "-"
  path: apps/web/src/test/employee/import/import-step-upload.test.tsx:180
  evidence: Pengujian mengklaim adanya aksi retry, tetapi tidak memeriksa tombol `Coba Lagi` maupun pemanggilan `refetch`.
  fix: Klik tombol `Coba Lagi` dan periksa pemanggilan mock `refetch`.

Coverage: Pengujian unggahan, parameter Talenta, pesan error, unduhan templat, permission, nomor baris AC145, dan mutation hooks.

Limitations: Review statis terhadap cuplikan dan dua file tambahan. Implementasi tabel, BFF routes, serta regresi pemanggil lain CsvUploadPanel belum diverifikasi. Pengujian tidak dijalankan.
```

## Dispositions

| Finding | Severity | Decision | Fix or reason |
|---|---|---|---|
| s1 F1 | medium | accepted | Keep the Talenta state learned from a 400 `IMPORT_PARAMETERS_REQUIRED` until the user changes the file; a later error (429) does not hide the fields. Test it. |
| s2 F1, s3 F1 | medium | rejected | BR66 adopts the shared `handleCsvUpload`; its refusals (`lib/import-file-route.server.ts:57`, `:81`, `:82`) carry Indonesian messages, and the panel shows the server message for a code outside the map (`ui.md` → Error alert row). BR61 governs the four API codes, which keep their status (AC140, Go tests). Every other import uses the same BFF codes. |
| s2 F2, s3 F2, s3 F3 | medium | rejected | The checks moved to the API, and the refusal stays: an empty file answers 400 `IMPORT_FILE_INVALID` "no data row" (`import_parse_test.go:348`, BR24 "nothing" case); a `company_code` over 20 characters answers 422 from the route validator (AC138, `import_handler_test.go`); the stage lookup trims and upper-cases the company code (`import_stage.go:165`), and the screen fills both fields from select controls. The extra API call for these inputs is accepted under BR66. |
| s3 F4 | low | accepted | Test the production route configuration through injectable dependencies, not handlers defined in the test. |
| s4 F1 | medium | accepted | AC146 test: fill the two Talenta fields one by one, check the button state after each, then check the uploaded params. |
| s4 F2 | medium | accepted | Simulate the failure after the user chose and uploaded the file; check that the file stays chosen and that the Talenta fields appear on `IMPORT_PARAMETERS_REQUIRED`. |
| s4 F3 | low | accepted | List the four codes and their texts explicitly in `use.import-form.test.tsx`. |
| s4 F4 | low | accepted | Keep the assertion that the `#` comment-row hint shows. |
| s4 F5 | low | accepted | Click "Coba Lagi" and check the `refetch` call. |
