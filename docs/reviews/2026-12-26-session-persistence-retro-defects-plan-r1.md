# Plan review r1 — session persistence retro defects (refresh core)

- Reviewed commit: `04f72a30`
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: PLAN, round 1
- Fix commit: `07bcfd83`

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] Semua SR-AC memiliki nomor tugas, tetapi verifikasi T8–T11 belum membedakan beberapa implementasi yang benar dan salah. Celah terpenting mencakup waktu keputusan refresh, rollback aktivitas dan job push, serta dua jalur saat baris refresh hilang.

Findings:

- id: F1  
  severity: high  
  rule: SR-BR2, D14  
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:43  
  evidence: T8 mengganti jam melalui seam. SR-AC3–5 memeriksa hasil refresh, tetapi hasil itu dapat benar walaupun `created_at` memakai default database atau `iat` membaca jam kedua. Saat ini `auth/service.go:445` dan `:481` memanggil `IssuedAt` pada rotasi dan grace.  
  fix: Hitung pembacaan jam keputusan setelah lock. Gunakan waktu uji yang berbeda dari jam database aktual. Periksa `revoked_at`, `last_seen_at`, `created_at`, expiry, dan `iat` pada rotasi serta `iat` pada grace. Verifikasi pembulatan melalui sumber waktu produksi agar fake tidak menyembunyikan kesalahan SQL.

- id: F2  
  severity: medium  
  rule: SR-BR2  
  path: apps/api/internal/platform/devicesession/devicesession.go:197  
  evidence: `Issuer.Open` dan `auth/service.go:451` memakai `InsertRefreshToken` yang sama. N2 meminta parameter `created_at` untuk rotasi. Mempertahankan kueri `IssuedAt` login saja belum menjaga `created_at` baris pertama. Jalur penggantian kata sandi juga menerbitkan sesi baru.  
  fix: Tentukan sumber `created_at` untuk kedua pemanggil. Uji baris pertama dari `Issuer.Open` dan baris pengganti dari rotasi. Cantumkan berkas tes yang menjalankan kedua jalur.

- id: F3  
  severity: high  
  rule: SR-BR3, J02  
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:44  
  evidence: SR-AC6 dan SR-AC7 menghitung aktivitas dan notifikasi. Keduanya dapat lulus tanpa satu pun job River. `platform/notify/push.go:107` melewati enqueue saat push mati. Baris `:119` menjalankan `InsertManyTx` setelah notifikasi ditulis. Fake N3 dapat gagal sebelum mencapai penulisan tersebut.  
  fix: Jalankan kasus REUSE dengan push aktif. Periksa satu job yang merujuk notifikasi setelah commit. Paksa enqueue gagal setelah insert notifikasi. Periksa rollback sesi, keluarga, aktivitas, notifikasi, dan job. Periksa satu hasil setelah percobaan ulang.

- id: F4  
  severity: medium  
  rule: SR-AC7a, S02  
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:44  
  evidence: N3 hanya menyediakan kegagalan penulis notifikasi. `auth/service.go:501` melewati notifikasi untuk semua alasan selain `REUSE`. Fake tersebut tidak dapat memicu kegagalan aktivitas untuk `IDLE`, `ABSOLUTE`, atau `ACCOUNT_INACTIVE`.  
  fix: Tentukan cara menggagalkan insert aktivitas dalam transaksi pengujian. Untuk tiap alasan, verifikasi 500, keadaan keluarga dan sesi sebelum refresh, lalu satu aktivitas dengan alasan yang benar setelah percobaan ulang.

- id: F5  
  severity: high  
  rule: SR-BR4, D14  
  path: apps/api/internal/modules/auth/service.go:319  
  evidence: Refresh membaca baris sebelum lock di `:282`, lalu membacanya kembali di `:318`. Pembacaan kedua menyatukan `ErrNoRows`, ketidakcocokan akun, dan ketidakcocokan keluarga. Fixture cleanup SR-AC8 berhenti pada pembacaan pertama. Perbaikan di `:283` saja dapat meluluskan fixture tersebut.  
  fix: Pisahkan hasil pembacaan kedua. Tambahkan verifikasi deterministik untuk baris yang hilang di antara kedua pembacaan, serta sesi hilang ketika baris refresh masih ada. Uji ketidakcocokan akun dan keluarga secara terpisah. Periksa bahwa baris dan sesi pemilik tetap aktif.

- id: F6  
  severity: medium  
  rule: SR-AC9, SR-BR4  
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:45  
  evidence: T10 menjalankan tes Go di `internal/modules/auth`. Perintah itu tidak menjalankan tes BFF yang dirujuk SR-AC9 untuk respons tanpa kode sesi. T4 memeriksa teks kontrak. Pemeriksaan itu juga tidak membuktikan kredensial BFF ditolak sebelum token diperiksa.  
  fix: Cantumkan judul dan perintah tes BFF yang memeriksa tidak adanya pemberitahuan. Petakan penolakan kredensial BFF ke tes rute dengan token yang akan menghasilkan `SESSION_ENDED` bila pemeriksaan token tercapai.

- id: F7  
  severity: medium  
  rule: SR-BR5, S01  
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:46  
  evidence: SR-AC11 memakai token kedaluwarsa karena stamp hanya pada reauth. SR-BR5 mempertahankan `UNAUTHORIZED` pada ketiga rute. `me/sessions.go:233` juga memiliki hasil `SESSION_ENDED` ketika sesi berakhir selama reauth. T11 tidak menunjuk tes untuk dua rute lainnya atau cabang tersebut.  
  fix: Petakan tes rute untuk token sebelum stamp pada ketiga rute. Cantumkan tes ketika `SetSessionReauth` tidak memperbarui baris. Pada kasus kata sandi salah, gunakan kembali sesi untuk membuktikan sesi tetap aktif.

- id: F8  
  severity: medium  
  rule: Verifikasi RED  
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:42  
  evidence: T7 menentukan stamp S secara eksplisit pada SR-AC2. Login sudah memakai `IssuedAt`. T11 juga menandai SR-AC11 harus gagal dahulu, padahal penolakan token sebelum stamp merupakan perilaku yang dipertahankan. Satu kegagalan dalam kelompok tes tidak membuktikan setiap contoh mendeteksi cacat.  
  fix: Catat assertion RED per cacat. Untuk SR-AC2, gunakan stamp hasil writer dan periksa nilai absolut `iat` dari R awal. Tandai kasus penjaga yang sudah benar sebagai regresi hijau, termasuk SR-AC11.

- id: F9  
  severity: medium  
  rule: Verifikasi tugas  
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:42  
  evidence: T7–T11 memakai `go test ./internal/...`, dan T7 memakai `go tool sqlc diff`. Modul Go dan konfigurasi sqlc berada di `apps/api`. Perintah Bun pada baris yang sama memakai `--cwd apps/api` dari root. Satu direktori kerja tidak memenuhi kedua bentuk tersebut.  
  fix: Tetapkan root sebagai direktori awal. Jalankan Go dalam `(cd apps/api && …)`. Sebutkan pemuatan environment pengujian terisolasi untuk tes database. Catat judul tes yang benar-benar berjalan karena `go test -run` dapat sukses dengan nol kecocokan.

- id: F10  
  severity: medium  
  rule: Kepemilikan berkas, ADR 0032  
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:39  
  evidence: T4 menugaskan regenerasi `apps/api/internal/contract/api.gen.go` kepada track contract. Tabel Ownership melarang track tersebut menulis seluruh `apps/api/internal/`.  
  fix: Berikan pengecualian eksplisit untuk `apps/api/internal/contract/api.gen.go` pada track contract. Pertahankan satu pemilik berkas tersebut.

- id: F11  
  severity: medium  
  rule: L215  
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:43  
  evidence: Execution Context menetapkan satu executor BE. T8 mengubah sumber waktu dan T9 mengubah batas transaksi pada `auth/service.go` yang sama. Dependensi T8 → T9 mengurutkan tugas, tetapi tidak menetapkan peluncuran worker terpisah.  
  fix: Tetapkan satu tugas backend besar per `worker-start`. Mulai worker berikutnya dari SHA hasil tugas sebelumnya yang sudah diverifikasi. Catat batas peluncuran pada T7–T11.

- id: F12  
  severity: low  
  rule: Kepemilikan bukti  
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:47  
  evidence: T12 mencantumkan `–` pada Files, tetapi mewajibkan berkas bukti keamanan. Track docs dan QA sama-sama berwenang menulis ledger. T16 dan T17 juga boleh mulai setelah T15 dan menulis laporan QA yang sama.  
  fix: Cantumkan berkas bukti pada T12. Tetapkan penulis ledger per fase. Tetapkan satu penulis laporan QA atau urutkan penulisan bagian T16 dan T17.

Coverage: [Certain] Saya mencocokkan SR-BR1–5 dan seluruh 13 SR-AC dengan T4 serta T7–T17. Saya memeriksa enam berkas pemanggil yang diizinkan pada `04f72a30`. T4 mendahului implementasi BE. Konstanta di `platform/httpx` mematuhi A04. Tabel tugas memiliki sembilan kolom tanpa pipe internal. Regex `TestSRAC[345]` mencakup `TestSRAC4a_`, dan `TestSRAC[67]` mencakup `TestSRAC7a_`.

Limitations: Saya tidak menjalankan tes atau gate dan tidak mengubah berkas. Daftar SR-AB, isi tes, SQL, serta konfigurasi runner berada di luar cuplikan dan daftar berkas yang diizinkan. Saya tidak dapat memastikan judul tes yang sudah ada atau cakupan setiap SR-AB.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 (high) | Accepted | T8 adds `TestSRBR2_` tests: a seam time unlike the database clock; each written time (`revoked_at`, `last_seen_at`, `created_at`, expiry, rotation and grace `iat`) equals it; one test runs the production read and checks the millisecond rounding |
| F2 | Accepted | N2: the rotation writes through a new query with an explicit `created_at`; `Issuer.Open` keeps `InsertRefreshToken` and the column default |
| F3 (high) | Accepted | T9: SR-AC6 with push on checks 1 fan-out job; SR-AC7 fails the job insert after the notification row and checks the rollback of session, family, activity, notification, and job, then 1 of each after a retry |
| F4 | Accepted | N3: the activity insert fails through a test trigger on the activity table of the cloned test database; T9 runs SR-AC7a per reason |
| F5 (high) | Accepted | T10 and N5: separate tests for row gone before the lock, row gone between the reads (test hook), session gone with the row live, account mismatch, family mismatch (owner row and session stay live) |
| F6 | Accepted | T10 runs the BFF test `returns undefined when the code has no notice`, and a route test of a refused BFF credential with a token that would give `SESSION_ENDED` |
| F7 | Accepted | T11: SR-AC11 on each of the three routes; the reauth with the session row gone keeps `SESSION_ENDED`; the wrong-password case reuses the session afterwards |
| F8 | Accepted | Each `be` task names its RED-first tests and its green guards (SR-AC11, the no-code cases); SR-AC2 asserts the absolute `iat` R + 2 ms |
| F9 | Accepted | N0 and the commands: run from the root; Go inside `apps/api` with `.env.test`; `-v` and the PASS lines in the report (a `-run` with no match exits 0) |
| F10 | Accepted | Ownership: the contract track writes `apps/api/internal/contract/api.gen.go` as its one file under `apps/api/internal/`; the `be` track must not write it |
| F11 | Accepted | N0 and the `be` row: one task per `worker-start` launch; the next launch starts from the verified SHA |
| F12 | Accepted | T12 lists the evidence file; only the orchestrator writes the ledger; T17 depends on T16 (one writer at a time for the QA report) |

Candidate lessons: none new.
