# CODE review — hr-core track be-organization (worker B)

- Reviewed commits: c46d873 (slices o1–o5, base f14fc18 = worker A T21), dca3d35 (delta o6, base c46d873), 4b55f25 (delta o7, base dca3d35). Head of the track: cb44794 (adds only the security evidence file)
- Reviewer: Codex CLI, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet)
- o3 stopped twice without a verdict and was split into o3a and o3b. The o3a and o3b runs read test bodies from the checkout after it moved to dca3d35; contract_type_test.go and lookup_test.go did not change between c46d873 and dca3d35.
- Round verdict: APPROVED after the o4-F1 fix (no open high or medium finding)

## Dispositions

| Finding | Severity | Disposition | Evidence |
| --- | --- | --- | --- |
| o4-F1 | medium | accepted, fixed in 4b55f25 | The Jabatan job skipped every recipient when one was notified that day; now it deduplicates per recipient (test TestO_AC41_ALaterHolderOfTheSameDayIsNotifiedOnceAndTheLogLineStaysOne) |
| o2-F1 | high | rejected | `CloseLiveContract` sets `daterange(lower, ends_on, '[)')`: the upper bound is exclusive, so a new contract on 2026-07-01 gives the old one the last day 2026-06-30 (`organization/queries.sql:190-195`, test asserts 2026-06-30) |
| o3b-F1 | medium | rejected for code; doc gap accepted | BR24 decides that reference lookups need an active session and no key (user decision). The S01 text in `backend-dev-flow/references/rules.md` names only the Settings lookups; the ARC records step adds the organization lookups |
| o6-F1 | medium | rejected | ADR 0035 line 37: a row out of scope answers 404, and a list leaves the row out; the employee list follows the same rule |
| o7-F1 | medium | rejected | `reject` runs inside the per-employee transaction after `LockEmployeeForSync` (`jabatan_job.go:126-128`), so two overlapping runs take turns per employee and cannot both insert |

## Slice o1

```text
Verdict: APPROVED  
Summary: [Certain] Saya membaca excerpt slice o1 sampai baris terakhir. Tidak ada temuan high atau medium pada penambahan dan pembatalan assignment yang tercakup excerpt.

Findings: None

Coverage: `assignment.go`, `assignment_handler.go`, `service.go`, `service_request.go`, `errors.go` — excerpt lengkap dibaca.

Limitations: Pemeriksaan dibatasi pada excerpt yang diberikan. Body tes, aturan backend, dan dokumen modul belum dibaca.```

## Slice o2

```text
Verdict: REVISE

Summary: [Certain] Penutupan kontrak terbuka menyimpan tanggal mulai kontrak baru sebagai tanggal akhir kontrak lama. Karena kedua tanggal bersifat inklusif, kontrak bertumpang tindih satu hari; ini melanggar aturan overlap dan dapat membuat query daftar mengembalikan dua kontrak pada tanggal yang sama.

Findings:

- id: o2-F1
  severity: high
  rule: BR20
  path: apps/api/internal/modules/organization/contract.go:177
  evidence: `CloseLiveContract` dipanggil dengan `EndsOn: pgDate(starts)`. Komentar dan tes menyatakan kontrak lama harus berakhir sehari sebelum kontrak baru dimulai, tetapi nilai yang disimpan adalah hari mulai kontrak baru. Tes `TestO_AC40_ANewContractClosesTheOpenOneTheDayBefore` mengharapkan `2026-06-30` untuk kontrak baru mulai `2026-07-01`, sementara implementasi mengirim `2026-07-01`.
  fix: Simpan `starts.AddDate(0, 0, -1)` sebagai tanggal akhir kontrak lama.

Coverage: `/tmp/hr-core/ex-org-o2.md` dibaca lengkap, baris 1–507. Badan tes `contract_test.go` dibaca untuk overlap, aturan tanggal akhir, default months, batas fixed-term, penutupan kontrak, dan penulisan paralel. Aturan D03, D12, D14, S01, S02, S11 dibaca.

Limitations: Tidak membaca semua badan tes yang disebut dalam excerpt. Tidak menjalankan Git atau tes, sesuai instruksi.```

## Slice o3a

```text
Verdict: APPROVED  
Summary: [Certain] Saya membaca diff lengkap sampai baris terakhir dan badan tes kontrak type yang tersedia. Tidak ada temuan terbuka dalam cakupan yang ditinjau.

Findings:
- None

Coverage: `/tmp/hr-core/ex-org-o3a.md` dibaca lengkap (baris 1–371); `apps/api/internal/modules/organization/contract_type_test.go` dibaca lengkap.

Limitations: File aturan `backend-dev-flow/references/rules.md` dan aturan backend pada AGENTS.md belum diperiksa dengan `grep`. Tidak menjalankan git atau tes, sesuai instruksi.```

## Slice o3b

```text
Verdict: REVISE

Summary: [Certain] Kedua lookup memakai pengecualian tanpa permission yang tidak tercantum dalam S01. BR24 mengizinkan lookup tanpa key, tetapi aturan rute tetap mewajibkan permission kecuali pengecualian S01 yang disebut eksplisit.

Findings:
- id: o3b-F1
  severity: medium
  rule: S01
  path: apps/api/internal/modules/organization/routes.go:35
  evidence: Rute divisions dan positions hanya memakai Authenticate, RequireActive, dan Validate. S01 mewajibkan RequirePerm pada setiap rute modul; pengecualian lookup yang terdaftar hanya untuk Settings, auth, dan me.
  fix: Tetapkan permission key untuk kedua rute lookup dan pasang RequirePerm setelah RequireActive, atau perbarui aturan S01 melalui perubahan yang disetujui sebelum memakai pengecualian baru.

Coverage: `/tmp/hr-core/ex-org-o3b.md` baris 1–194; `apps/api/internal/modules/organization/lookup_test.go`; `.agents/skills/backend-dev-flow/references/rules.md` baris 28–34, 124, 133–135, 153, 202.

Limitations: Diff yang diberikan berakhir di baris 194, jadi belum mencapai baris terakhir file 201. Saya belum membaca badan tes lain.```

## Slice o4

```text
Verdict: REVISE  
Summary: [Certain] The job’s rejection dedupe can suppress notifications for eligible recipients. This leaves BR13 unmet when the eligible recipient set changes between runs on the same day.

Findings:
- id: o4-F1
  severity: medium
  rule: D14
  path: apps/api/internal/modules/organization/jabatan_job.go:242
  evidence: `reject` returns when any recipient row is already notified. If a newly eligible `employee:manage` holder enters the company scope later that day, their notification row is not yet present, but `repeat` is true for an earlier recipient, so the job skips notification creation for everyone. BR13 and AC41 require one notification for each eligible account per row and day.
  fix: Deduplicate per recipient. Insert notifications for each fresh recipient even when other recipients were already notified. Write the activity log only when no prior notification exists for the row and day.

Coverage: `ex-org-o4.md` read completely (lines 1–457); `jabatan_job_test.go` read through line 200; backend rules D12/D14 and organization BR13/AC41 read.

Limitations: Did not run git or tests, per instruction.```

## Slice o5

```text
Verdict: **APPROVED**

Summary: [Certain] Saya membaca seluruh excerpt sampai baris terakhir. Tidak ada temuan high atau medium pada SQL, guard penghapusan RBAC, atau pelebaran scanner BSEC001.

Findings: Tidak ada.

Coverage: `/tmp/hr-core/ex-org-o5.md` baris 1–616; `.agents/skills/backend-dev-flow/references/rules.md` bagian indeks aturan; `apps/api/internal/modules/rbac/assignment_guard_test.go` baris 1–110.

Limitations: Saya tidak menjalankan Git atau test, sesuai instruksi. Saya tidak membaca badan test scanner selain diff yang tercantum di excerpt.```

## Slice o6

```text
Verdict: REVISE

Summary: **[Certain]** Prioritas assignment sekarang dibaca pada tanggal bisnis saat penulisan, sehingga mendukung assignment yang dimulai sebelum versi Settings pertama. **[Certain]** Job expiry berjalan per kontrak dalam batch berukuran tetap, memakai transaksi untuk notice dan notifikasi, serta memakai unique key untuk deduplikasi.

Findings:

- id: o6-F1
  severity: medium
  rule: S05
  path: apps/api/internal/modules/organization/expiry.go:55
  evidence: Jika `CompanyID` diminta di luar scope, service mengembalikan halaman kosong. S05 mensyaratkan akses ke baris di luar scope menghasilkan 404; perilaku kosong membuat filter perusahaan yang tak berwenang tampak seperti hasil sah tanpa akses.
  fix: Kembalikan error 404 saat filter `CompanyID` berada di luar scope, lalu sesuaikan tes rute untuk memverifikasi respons tersebut.

Coverage: `/tmp/hr-core/ex-org-o6.md` dibaca lengkap (baris 1–598); `apps/api/internal/modules/organization/expiry_test.go` dibaca lengkap; rule D03, D09, D10, D12, D14, S01, S05, S09, S22, T02, T09, T10 diperiksa.

Limitations: Tidak menjalankan git atau test, sesuai instruksi.```

## Slice o7

```text
Verdict: REVISE  
Summary: [Certain] Deduplikasi per penerima sudah benar, query memeriksa penerima sekaligus tanpa N+1, dan tes mencakup tiga run serta satu log. Namun, dua run yang tumpang tindih dapat membaca status sebelum salah satunya menyimpan notifikasi dan kemudian sama-sama mengirimkannya.  
Findings:
- id: o7-F1
  severity: medium
  rule: BR13
  path: apps/api/internal/modules/organization/jabatan_job.go:225
  evidence: `reject` membaca `Notified` lalu melewati penerima yang sudah ada. `notify.Insert` dijalankan belakangan, tanpa operasi atomik atau kunci unik per penerima, sehingga run paralel dapat sama-sama memasukkan notifikasi.
  fix: Jadikan deduplikasi dan insert atomik per penerima, misalnya dengan unique constraint dan `ON CONFLICT DO NOTHING`; log hanya saat tidak ada notifikasi yang sudah ada.
Coverage: Membaca seluruh `/tmp/hr-core/ex-org-o7.diff` sampai akhir, lalu memeriksa implementasi `reject` dan query penerima.
Limitations: Tidak menjalankan git atau tes, sesuai instruksi.```
