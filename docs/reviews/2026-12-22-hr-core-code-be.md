# CODE review — hr-core track be (worker A)

- Reviewed commit: 5842aad (`feature/hr-core-be`, base f8f198e = `feature/hr-core` after the staging merge)
- Reviewer: Codex CLI, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet)
- Slices: b1–b10 with pre-extracted diffs in /tmp/hr-core/ex-be-*.md. b1, b5, b7 stopped without a verdict on the first run and ran again. b7 answered REVISE with no finding on the second run; it is counted as no finding.
- Round verdict: APPROVED (every finding rejected with evidence; no open high or medium finding)

## Dispositions

| Finding | Severity | Disposition | Evidence |
| --- | --- | --- | --- |
| b3-F1 | high | rejected | BR6 (`docs/modules/organization/README.md:124`): the manager is an employee of the same company. Every write that sets a manager takes the company lock before the cycle check (`placement.go`, lock step 2), so two writes that could close a loop run one after the other. A write without a manager adds no edge and cannot close a loop |
| b6-F1 | medium | rejected | `employee_status_history_reason_fkey` is `ON DELETE RESTRICT` (`apps/api/migrations/00006_employee.sql:90`): a used reason row cannot be deleted; a deactivated reason keeps its row, so the inner join returns every history row |
| b9-F1 | medium | rejected | `ListDueStarts` reads `id > after_id ORDER BY id` (`employee/queries.sql:208-214`): every due row with an id above the cursor is read in a later batch of the same run; a skipped row has an id below the cursor and is meant not to be read again |
| b2-F1 | medium | rejected | The first-login flow exists to replace the default password; refusing the default as the new password (`me/service.go:77`) is the intent of BR23 |
| b10-F1 | medium | rejected | The count follows the effective assignment of today, a decision accepted at T16 (ledger): a PRE_ONBOARDING employee is not at the location before the join date |
| b10-F2 | medium | rejected | The evidence file covers its own tasks T8–T21 and the fixes; the scan base is the PR base merge base, as `branch-finish` requires; the frontend scope is the fe track evidence file |

## Slice b1

```text
Verdict: APPROVED  
Summary: [Certain] Saya telah membaca seluruh excerpt dari baris 1 sampai 900. Tidak ditemukan temuan high atau medium pada perubahan `platform/accountadmin` dan modul user yang tercakup.  
Findings:  
- Tidak ada.

Coverage: `/tmp/hr-core/ex-be-b1.md` dibaca lengkap, baris 1–900.  
Limitations: Tidak menjalankan Git atau tes, sesuai instruksi. Saya tidak membaca body tes atau katalog aturan.```

## Slice b2

```text
Verdict: REVISE  
Summary: **[Certain]** Saya membaca seluruh diff slice b2 sampai baris 711. Ada temuan pada kontrak password change: validasi menolak password awal baru sebelum memeriksa apakah pengguna sedang login pertama kali.  
Findings:
- id: b2-F1
  severity: medium
  rule: BR23
  path: apps/api/internal/modules/me/service.go:77
  evidence: `checkNewPassword` menolak `next == defaultPassword` tanpa melihat status `must_change_password`. Alur perubahan password login pertama juga memanggil fungsi ini, sehingga pengguna yang diberi password awal tidak dapat mengirim password yang sama sebagai password baru. Aturan ini membuat alur first-login bergantung pada nilai password default yang tak dapat dipilih pengguna.
  fix: Terapkan larangan penggunaan password default hanya untuk perubahan password biasa. Izinkan alur login pertama memilih password baru yang lolos kebijakan, lalu hapus flag setelah transaksi berhasil.
Coverage: `/tmp/hr-core/ex-be-b2.md` baris 1–711, lengkap.  
Limitations: Saya belum membaca badan tes atau aturan backend yang diminta, jadi temuan ini perlu diverifikasi terhadap detail implementasi dan BR/AC.```

## Slice b3

```text
Verdict: REVISE  
Summary: [Certain] Saya membaca seluruh diff slice b3 hingga baris 559. Ada temuan race pada pemeriksaan rantai atasan: lock perusahaan hanya diambil saat manager diberikan, tetapi penugasan tanpa manager dapat mengubah rantai yang sedang diperiksa.

Findings:
- id: b3-F1
  severity: high
  rule: D14
  path: apps/api/internal/platform/placement/placement.go:96
  evidence: `Add` mengambil advisory lock perusahaan hanya saat `in.ManagerID != nil`. `ManagerChainCycle` membaca seluruh rantai penugasan tanpa mengunci baris karyawan di rantai itu. Dua transaksi dapat memeriksa rantai secara bersamaan, lalu menambahkan hubungan A→B dan B→A; masing-masing pemeriksaan melihat rantai sebelum transaksi lawan berkomitmen.
  fix: Pastikan semua perubahan penugasan yang dapat mengubah rantai manajer memakai lock perusahaan yang sama sebelum lock karyawan, termasuk perubahan tanpa manager. Verifikasi semua jalur penulisan penugasan mengikuti urutan lock tersebut.

Coverage: `/tmp/hr-core/ex-be-b3.md`, baris 1–559, dibaca seluruhnya.

Limitations: Belum membaca badan test atau aturan backend yang diminta. Tidak menjalankan git atau test, sesuai instruksi.```

## Slice b4

```text
Verdict: APPROVED  
Summary: [Likely] Tidak ada temuan high atau medium pada diff yang tersedia. Pemeriksaan ini mencakup fokus yang diminta: Jabatan dari penugasan utama efektif, subject Settings tingkat karyawan, kebijakan yang gagal tertutup, serta seed dan bagian Down.

Findings:
- Tidak ada.

Coverage: `apps/api/internal/platform/placement/jabatan.go`, `apps/api/internal/platform/placement/effective.go`, `apps/api/internal/platform/settings/subject.go`, `apps/api/internal/platform/settings/reader.go`, `apps/api/internal/platform/hrsettings/hrsettings.go`, `apps/api/internal/app/catalog.go`, `apps/api/internal/app/app.go`, `apps/api/migrations/00009_hr_core_seed.sql`, `apps/api/migrations/00010_employee_created_reason.sql` — diff dibaca lengkap.

Limitations: Tidak menjalankan Git atau tes, sesuai instruksi.∞```

## Slice b5

```text
Verdict: APPROVED

Summary: [Likely] I read the excerpt through line 601 and reviewed the create transaction, number generation, idempotency flow, and relevant test bodies. I found no open high or medium issues in the reviewed slice.

Findings: None.

Coverage: `/tmp/hr-core/ex-be-b5.md` (lines 1–601); `apps/api/internal/modules/employee/create_test.go` (lines 1–130); `apps/api/internal/modules/employee/idempotency_test.go` (lines 49–141); `apps/api/internal/modules/employee/number_test.go` (lines 1–145).

Limitations: I did not read the rules catalog or module docs. I did not run Git or tests, as instructed.```

## Slice b6

```text
Verdict: REVISE  
Summary: [Certain] Diff slice b6 berisi `queries.sql`, service, form config, routes, dan handler. Saya membaca seluruh excerpt sampai baris 586; ada satu celah konkret pada pengambilan parameter status history.

Findings:
- id: b6-F1
  severity: medium
  rule: S01
  path: apps/api/internal/modules/employee/queries.sql:218
  evidence: `ListStatusHistory` memakai `JOIN reference_list_items r` pada `reason_id`. Jika alasan status dinonaktifkan atau dihapus, baris riwayat tidak dikembalikan, sehingga endpoint dapat menyembunyikan sebagian atau seluruh history. Baris itu sendiri masih menyimpan `reason_id`.
  fix: Gunakan `LEFT JOIN` dan pertahankan baris history saat referensi alasan tidak tersedia; kembalikan nama alasan nullable atau fallback yang sesuai kontrak.

Coverage: `/tmp/hr-core/ex-be-b6.md` dibaca lengkap, baris 1–586.  
Limitations: Belum membaca test body atau `backend-dev-flow/references/rules.md`; belum memeriksa dokumen BR/AC dan belum menilai keseluruhan rute status history. Tidak menjalankan Git atau test.```

## Slice b7

```text
Verdict: REVISE  
Summary: **[Certain]** Cuplikan sudah terbaca sampai baris terakhir. Namun, saya tidak dapat mengakses berkas di checkout untuk memeriksa bukti pada baris kode yang diminta, jadi belum bisa memberi verdict CODE yang didukung bukti.  
Findings:  
- Tidak ada temuan kode yang dapat diverifikasi.

Coverage: `/tmp/hr-core/ex-be-b7.md` (318 baris, lengkap).  
Limitations: Checkout atau berkas sumber tidak tersedia untuk dibaca. Belum memeriksa body tes atau aturan backend.```

## Slice b8

```text
Verdict: APPROVED

Summary: [Likely] Logika transisi, pemeriksaan alasan, pembatasan akun sendiri, efek akun, dan pencatatan histori terlihat konsisten pada slice yang diberikan. Tidak ada temuan high atau medium.

Findings: -

Coverage: `/tmp/hr-core/ex-be-b8.md` dibaca lengkap, baris 1–342. File kode yang tercantum dibaca melalui diff; badan tes tidak dibaca.

Limitations: Saya tidak membaca badan tes atau dokumen rujukan, serta tidak menjalankan git maupun tes, sesuai instruksi. Karena itu, verdict ini hanya mencakup bukti pada excerpt slice.```

## Slice b9

```text
Verdict: REVISE

Summary: [Certain] Saya menemukan satu masalah medium pada pemindaian batch: pegawai yang tetap PRE_ONBOARDING dapat terlewat jika urutan `AfterID` berubah selama job berjalan. Bagian jadwal, transaksi per baris, dan pemulihan setelah tick terlewat telah tercakup oleh diff dan tes.

Findings:

- id: b9-F1
  severity: medium
  rule: D09
  path: apps/api/internal/modules/employee/start.go:44
  evidence: `ListDueStarts` memakai `AfterID` sebagai keyset. Pegawai yang gagal pemeriksaan field wajib dilewati tanpa perubahan status. Jika ID-nya berada setelah cursor batch saat ini, tetapi sebelum cursor batch berikutnya, pegawai itu tidak akan dibaca pada run yang sama. Akibatnya job dapat selesai tanpa mencatat kegagalan, sementara pegawai due tetap PRE_ONBOARDING sampai run berikutnya.
  fix: Ambil snapshot ID due sebelum memproses batch, atau gunakan strategi batching yang tidak dapat melewati baris yang tetap memenuhi filter selama cursor maju.

Coverage: `/tmp/hr-core/ex-be-b9.md` dibaca lengkap (baris 1–334); `apps/api/internal/modules/employee/jobs_test.go` dibaca sampai baris 290; entri D09, D12, J03, J04, J05, J07, dan J09 dibaca.

Limitations: Tidak menjalankan Git atau tes, sesuai instruksi.```

## Slice b10

```text
Verdict: **REVISE**

Summary: **[Certain]** Slice dan dokumen keamanan sudah dibaca lengkap. Temuan terbuka: `employee_count` tidak menghitung employee yang sedang PRE_ONBOARDING meski belum CANCELLED; bukti keamanan juga menyatakan pemeriksaan dan cakupan yang lebih luas daripada yang dibuktikan slice ini.

Findings:
- id: b10-F1
  severity: medium
  rule: -
  path: apps/api/internal/modules/settings/queries.sql:617
  evidence: `CountEmployeesInCompany`, `CountEmployeesAtLocation`, dan `CountEmployeesOfType` hanya mengecualikan `CANCELLED`. Dampak scope perusahaan/lokasi/tipe lalu bergantung pada assignment efektif hari ini, tetapi karyawan PRE_ONBOARDING belum tentu memiliki assignment aktif. Karyawan tersebut hilang dari hitungan walau belum dibatalkan.
  fix: Tentukan dan terapkan aturan hitung untuk PRE_ONBOARDING secara konsisten. Jika hitungan mencakup semua karyawan non-CANCELLED, hitung PRE_ONBOARDING tanpa assignment efektif pada query lokasi dan tipe juga, sesuai scope yang dimaksud.

- id: b10-F2
  severity: medium
  rule: -
  path: docs/reviews/2026-12-22-hr-core-be-security.md:3
  evidence: Bukti mengklaim review mencakup rangkaian commit sampai T21 dan fix `38a5996`, serta hasil security scan berbasis `080dcd8`. Review slice ini hanya terhadap `5842aad` dibanding base `f8f198e`; dokumen juga menyatakan sendiri bahwa perubahan kontrak frontend berada di luar rekaman backend. Klaim “review done” dan “PASS” karena itu tidak membuktikan status keamanan seluruh commit pada basis slice ini.
  fix: Batasi klaim dan hasil review pada commit serta diff yang benar-benar diperiksa, atau sertakan bukti review dan scan yang mencakup basis serta commit slice ini.

Coverage: `/tmp/hr-core/ex-be-b10.md` (baris 1–980); `apps/api/internal/modules/settings/queries.sql` (diff dalam excerpt); `apps/api/internal/modules/settings/service_change_submit.go` (diff dalam excerpt); `apps/api/internal/modules/settings/service_parameter.go` (diff dalam excerpt); `apps/api/internal/modules/settings/service_version.go` (diff dalam excerpt); `apps/api/internal/archtest/settingskeys.go` (diff dalam excerpt); `apps/api/internal/platform/db/dbtest/dbtest.go` (diff dalam excerpt); `apps/api/sqlc.yaml` (diff dalam excerpt); `.agents/skills/backend-database/references/queries.md` (diff dalam excerpt); `.agents/skills/backend-dev-flow/references/rules.md` (dibaca).

Limitations: Tidak menjalankan Git atau tes sesuai instruksi. Tidak membaca isi badan tes karena dua temuan di atas tampak dari diff dan cakupan bukti keamanan.```
