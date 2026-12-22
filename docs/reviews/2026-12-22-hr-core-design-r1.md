# DESIGN review r1 — hr-core (employee, organization)

- Reviewed commit: f68bdaa
- Reviewer: Codex CLI 0.179.0, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet)
- Slices: e1 (employee README), e2 (employee ui, api), e3 (employee data, flow), o1 (organization README), o2 (organization ui, api), o3 (organization data, flow), x1 (ADR 0037, settings delta)
- o2 answered BLOCKED once (a zsh startup warning in the sandbox); x1 answered BLOCKED twice (warning, then too many reference files). Both reran; BLOCKED replies are treated as unread.
- Round verdict: REVISE

## Slice e1

```text
Verdict: REVISE  
Summary: [Certain] R1 tetap diperlakukan sebagai keputusan tetap. Namun, izin konfigurasi password awal tidak konsisten dengan alur first-login yang diwajibkan, dan kriteria uji tidak mencakup batas akses rute sesi terbatas.

Findings:
- id: e1-F1
  severity: medium
  rule: S25
  path: docs/modules/employee/README.md:BR11, BR23, AC18, AC36
  evidence: BR11 mengizinkan konfigurasi password awal selama memenuhi panjang minimum, sedangkan BR23 mewajibkan password baru valid; AC38 hanya menolak password yang sama dengan default atau di bawah kebijakan. Jika konfigurasi memakai password yang memenuhi panjang tetapi tidak memenuhi kebijakan password baru, pengguna tidak dapat melewati flag wajib ganti password.
  fix: Samakan validasi konfigurasi dengan seluruh kebijakan password yang berlaku pada endpoint ganti password, dan tambahkan AC untuk nilai konfigurasi yang gagal pada aturan kebijakan lain.

- id: e1-F2
  severity: medium
  rule: S25
  path: docs/modules/employee/README.md:BR23, AC36
  evidence: BR23 membatasi semua `/api/app/*` kecuali ganti password, profil sendiri, permissions, refresh, dan logout. AC36 hanya menguji daftar karyawan serta sebagian pengecualian; ia tidak membuktikan bahwa rute mutasi lain ditolak atau pengecualian permissions dan refresh tetap berfungsi. Kesalahan allowlist berisiko memberi sesi awal akses API sebelum password diganti.
  fix: Tambahkan kriteria black-box yang memeriksa rute terlindungi lain, seluruh pengecualian, dan penolakan akses untuk flag wajib ganti password.

Coverage: `docs/modules/employee/README.md` dibaca lengkap; memeriksa tujuan, temuan kode, izin, BR1–BR23, AC1–AC40, abuse cases, SOP decisions, asumsi, serta referensi silang terbatas ke README organization dan `docs/product-context.md`. Membaca indeks aturan backend dan frontend; menilai aturan terkait transaksi, transisi status, idempotensi, otorisasi, kontrak, dan sesi.

Limitations: Tidak membaca `ui.md`, `api.md`, `data.md`, `flow.md`, ADR 0035, maupun detail lanjutan katalog aturan karena pemeriksaan ini menemukan dua masalah yang dapat dibuktikan dari README. Tidak memeriksa implementasi, menjalankan tes, atau gate.```

## Slice e2

```text
Verdict: REVISE  
Summary: [Certain] Ada dua cacat pada desain API: izin pembaca daftar tidak cocok dengan kebutuhan picker Atasan, dan ketentuan respons idempotensi bertentangan. Keduanya dapat membuat alur gagal atau kontrak sulit diuji.

Findings:
- id: e2-F1
  severity: medium
  rule: S01
  path: docs/modules/employee/ui.md
  evidence: Tabel `Create /employees/new` memberi picker Atasan izin `employee:read`, tetapi tabel `Screens` hanya mensyaratkan `employee:manage` untuk membuka form. `api.md` menyatakan `GET /employees` memerlukan `employee:read`. Aktor yang hanya memiliki `employee:manage` tidak dapat memuat opsi Atasan, walau dapat membuka dan menyimpan form.
  fix: Tetapkan prasyarat izin yang konsisten: misalnya mensyaratkan `employee:read` bersama `employee:manage` pada form, atau sediakan lookup Atasan yang diizinkan untuk aktor pengelola.
- id: e2-F2
  severity: medium
  rule: S11
  path: docs/modules/employee/api.md
  evidence: Bagian “Idempotency” mengatakan key dan hash yang sama mengembalikan employee dengan `200`; tabel endpoint POST create menetapkan sukses `201`. Klien retry tidak dapat mengandalkan status respons yang ditentukan.
  fix: Tetapkan status untuk replay idempotensi secara eksplisit dan selaraskan tabel endpoint serta perilaku UI.

Coverage: `docs/modules/employee/ui.md` dan `api.md` dibaca sampai baris 150; `AGENTS.md` bagian aturan backend, frontend, dan writing standard; `docs/product-context.md`; izin form, daftar, scope perusahaan, alur akun, error, dan idempotensi yang tercantum dalam slice.  
Limitations: Tidak dapat memeriksa seluruh UI karena berkas melampaui batas 150 baris; aturan katalog, README, data, DESIGN, permissions, dan kode modul user/organization tidak dibaca.```

## Slice e3

```text
Verdict: REVISE  
Summary: [Certain] Aturan wajib, konteks produk, kedua berkas slice, dan README employee telah diperiksa. Ditemukan masalah transaksi idempotensi dan penguncian yang dapat membuat create parsial atau melanggar urutan lock.

Findings:
- id: e3-F1
  severity: high
  rule: D03, D14
  path: docs/modules/employee/flow.md:25-42
  evidence: Urutan create menulis `employee_create_requests` sebelum `BEGIN`, lalu membuat account, employee, akses perusahaan, assignment, dan history di transaksi berikutnya. Jika transaksi gagal, request key tetap tersimpan tanpa hasil yang sukses; replay dengan hash sama lalu meminta “stored result (201 replay)”. Urutan ini juga menyatakan lock order account session lock → `RBAC_GRANT`, tetapi employee belum dibuat dan tidak menjelaskan lock yang diambil saat reservasi request key.
  fix: Masukkan reservasi request key dan seluruh record create ke satu transaksi. Pada replay, baca hasil yang sudah committed; pastikan jalur konflik memakai urutan lock yang sama dan mendefinisikan perilaku saat request pertama masih berjalan.

Coverage: Membaca AGENTS.md bagian Backend rules, Frontend rules, dan Writing standard; `docs/product-context.md`; seluruh `docs/modules/employee/data.md` dan `flow.md`; serta README employee untuk BR/AC dan klarifikasi yang relevan. Menilai model, constraints, query, enum, state machine, create sequence, restricted session, jobs, cross-module calls, scope perusahaan, akun default, audit, dan keputusan SOP yang berlaku.

Limitations: Tidak membaca migration, kode platform, `user/assign.go`, `user/service.go`, README organization, atau katalog SOP lengkap. Batasan pembacaan perintah yang ditetapkan pengguna membuat klaim terhadap implementasi dan detail organisasi tidak dapat diverifikasi. Tidak menjalankan Git, tes, atau gate.```

## Slice o1

```text
Verdict: REVISE  
Summary: [Certain] BR13 and its acceptance criteria do not define how a future primary assignment is authorized when the scheduled job applies it. The review checked the organization README and required context; other design files were not checked in depth.

Findings:
- id: o1-F1
  severity: high
  rule: S14
  path: docs/modules/organization/README.md: BR13; AC17; AB11
  evidence: BR13 says the daily job “applies a stored decision and refuses a protected Jabatan,” while AB11 says it “refuses a protected Jabatan and writes a log line.” Neither specifies what happens if the target Jabatan’s permission keys or system status change after scheduling. AC17 only tests successful application and session revocation. A future assignment can therefore be accepted under the operator’s authority, then apply a Jabatan the employee’s access should no longer receive, or leave the account unchanged without a specified observable outcome.
  fix: Define the job’s authorization behavior for a target Jabatan that becomes protected or changes permission keys before its effective date. Specify whether it rechecks delegation, how it handles failure, and test that outcome in AC17.

Coverage: Read `AGENTS.md` (required sections included), `docs/product-context.md`, and `docs/modules/organization/README.md` completely. Checked the README’s purpose, scope, BR1–BR26, AC1–AC40, abuse cases, SOP decisions, clarifications, and stated security, integrity, permission, and domain claims against the required backend/frontend rule catalogs and product context.

Limitations: Did not read `organization/ui.md`, `api.md`, `data.md`, `flow.md`, or the employee and settings README files. Did not inspect implementation claims against source code. No tests or gates were run.```

## Slice o2

```text
Verdict: REVISE  
Summary: [Certain] Dua temuan medium terbuka: baris izin `Jenis Kontrak` bertentangan dengan endpoint dan permission matrix, serta daftar assignment tidak menetapkan apakah hasilnya lengkap atau hanya yang berlaku.

Findings:
- id: o2-F1
  severity: medium
  rule: S01
  path: docs/modules/organization/ui.md:75
  evidence: Tabel `Jenis Kontrak` memberi akses `employee:read` untuk GET, sementara `api.md:20` menyatakan `GET /contract-types` memakai `employee:read`, tetapi README BR23 menyatakan contract types perlu `master-data:manage` untuk ditulis. Di UI permission matrix, `View contract types` mengizinkan ketiga peran, termasuk HR operator dan Reader, tanpa menjelaskan bahwa daftar ini memang boleh dibaca oleh mereka.
  fix: Selaraskan permission GET dan matrix dengan keputusan BR23. Jika jenis kontrak harus bisa dibaca oleh form kontrak, tetapkan secara eksplisit key baca yang berwenang dan sesuaikan BR23 serta matrix.
- id: o2-F2
  severity: medium
  rule: H03
  path: docs/modules/organization/api.md:8
  evidence: Endpoint assignment menyebut “Returns all rows, or the rows that apply on `as_of`”. UI hanya mendeskripsikan tabel dengan tanggal filter `Per tanggal`. “All rows” dapat berarti seluruh riwayat atau seluruh row aktif, sehingga perilaku tanpa `as_of` tidak dapat diuji secara tunggal.
  fix: Tetapkan secara eksplisit hasil tanpa `as_of` dan hasil dengan `as_of`, lalu samakan deskripsi API dan UI.

Coverage: Membaca seluruh `organization/ui.md` dan `organization/api.md`; memeriksa README BR/AC, product context, bagian instruksi AGENTS.md yang diwajibkan, DESIGN.md, serta indeks rule backend dan frontend.

Limitations: Saya tidak menjalankan tes atau gate sesuai instruksi. Tidak membaca `data.md` atau `permissions.yaml`; temuan berfokus pada konflik yang terlihat langsung pada dokumen slice dan README.```

## Slice o3

```text
Verdict: REVISE  
Summary: [Certain] `data.md` dan `flow.md` memiliki keputusan yang saling bertentangan soal urutan penguncian saat assignment mengubah Jabatan. Karena urutan lock menentukan deadlock dan konsistensi transaksi, dokumen perlu menetapkan satu urutan yang dapat diikuti.

Findings:
- id: o3-F1
  severity: high
  rule: D14
  path: docs/modules/organization/flow.md:11
  evidence: Alur menyatakan “lock employee row, advisory lock” sebelum validasi dan penutupan assignment. Namun bagian bawah menyatakan urutan D14 adalah “account session lock, then `RBAC_GRANT`, then the employee row”, lalu menyebut account locks diambil dahulu ketika langkah Jabatan berjalan. Ini membuat urutan lock berbeda dalam transaksi yang sama dan dapat menyebabkan deadlock pada permintaan bersamaan.
  fix: Tetapkan satu urutan lock untuk seluruh transaksi assignment, termasuk advisory lock, employee row, account session lock, dan `RBAC_GRANT`. Terapkan urutan tersebut konsisten pada sequence diagram dan catatan D14.

Coverage: `AGENTS.md` bagian Backend rules, Frontend rules, Writing standard; `docs/product-context.md`; seluruh `docs/modules/organization/data.md` dan `flow.md`; katalog rule backend dan frontend dibaca.  
Limitations: Saya tidak membaca README, migrasi, atau implementasi worker karena menemukan konflik D14 langsung dalam slice.```

## Slice x1

```text
Verdict: REVISE  
Summary: [Likely] ADR 0037 fits the single BFF and session model in ADR 0033, and the Settings delta is marked as planned without silently changing an approved BR or AC. However, ADR 0037 leaves the permission-based shell selection rule unclear and not testable.

Findings:
- id: x1-F1
  severity: medium
  rule: -
  path: docs/architecture/0037-two-shells-one-web-app.md:17-20
  evidence: The server sends an account to “the shell that its permissions allow,” but the decision does not name the permission keys or define behavior when an account can access neither shell. It says those keys will be added when the employee shell is designed (line 38), while also saying the shell-choice rule needs its own BR and AC then (line 41).
  fix: State that shell selection remains undecided until the employee shell design defines the permission keys and outcomes for accounts with neither or both shell permissions. Keep line 41’s requirement for a BR and AC.
- id: x1-F2
  severity: low
  rule: -
  path: docs/modules/settings/README.md:368-382
  evidence: The delta refers to `employee_id` and says the reader subject gets that field, but the slice does not define “subject.” The Settings vocabulary defines `Scope`, but not “reader subject.”
  fix: Define “reader subject” here or replace it with the existing term used by the Settings reader.

Coverage: Read all of ADR 0037, ADR 0033, and ADR 0035. Read the Settings README’s planned employee scope delta. Checked consistency with ADR 0033 and ADR 0035, the delta’s stated source BRs and no-change note, and terms used in the slice.  
Limitations: Did not inspect employee or organization module docs, Settings `data.md`, `docs/modules/README.md`, or current route groups; these were unnecessary to establish the findings above.```

## Dispositions (orchestrator, 2026-12-22)

| ID | Severity | Disposition | Evidence or fix |
|---|---|---|---|
| e1-F1 | medium | accepted | Validate the default password at API start against the full password policy of the change-password endpoint (not only the length). Add an AC for a configured value that fails another policy rule (start refuses). |
| e1-F2 | medium | accepted | Extend AC36 (or add ACs): a protected mutation route answers 403 PASSWORD_CHANGE_REQUIRED, and every allowlisted route (change password, own profile, permissions, refresh, logout) still works. Name the allowlist as one list in api.md. |
| e2-F1 | medium | rejected | `employee:manage` depends on `employee:read` (README Q9, user decision): every holder of manage holds read, so the Atasan picker always loads. Add one clarifying line in ui.md if it helps; no rule change. |
| e2-F2 | medium | accepted | Pick one replay status for POST /employees with the same key and hash (the repo pattern for replay), and use it in the endpoint table, the Idempotency section, and the UI. |
| e3-F1 | high | accepted | Reserve the request key inside the same transaction as every create record; a failed transaction leaves no key. Replay reads only a committed result. Define the answer while the first request still runs (the unique key wait or 409). Keep one lock order. |
| o1-F1 | high | accepted | The daily Jabatan job re-checks the target Jabatan at apply time (protected or system Jabatan, the S2-F2 subset against the recorded deciding actor's current keys). On failure it does not apply, keeps the assignment, writes a log line, and notifies the holders of employee:manage. Add the AC. |
| o2-F1 | medium | accepted | Contract types are reference data: serve the read as a `/lookups` route (id, name, category, default duration, active) without a permission key, as Q16 did for division and position; writes stay on master-data:manage. Align BR23, api.md, and the ui.md permission matrix. |
| o2-F2 | medium | accepted | Define GET assignments without `as_of` (for example: the full history, newest first) and with `as_of` (the rows that apply on that date); same text in api.md and ui.md. |
| o3-F1 | high | accepted | One lock order for every assignment and create transaction (for example: advisory lock, employee row, account session lock, RBAC_GRANT), written once in flow.md and cited by D14 and both sequences in employee and organization. |
| x1-F1 | medium | accepted | ADR 0037: state that the shell-selection rule stays open until the employee shell design names the keys and the outcome for an account with neither or both shells; keep the BR and AC requirement. |
| x1-F2 | low | accepted (cheap) | Use the existing Settings reader term instead of "reader subject", or define it once. |
