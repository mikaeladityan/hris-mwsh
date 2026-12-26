# CODE review r1 — session persistence retro defects, track be

- Reviewed commit: `d5d0830d` (diff `b90a4023..d5d0830d`, branch `bugfix/session-persistence-retro-defects-be`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: CODE (per track, Full), four slices in parallel: s1 production code, s2 SR-BR2 tests, s3 SR-BR3/SR-BR4 tests, s4 SR-BR1/SR-BR5 tests
- Verdict: REVISE in all four slices

## Reviewer replies (verbatim)

### Slice s1

Verdict: REVISE  
Summary: **[Certain]** Jam host masih menentukan apakah refresh `REUSE` membuat job push. Kode 401 juga keliru pada dua kondisi sesi, dan beberapa tes tetap lulus bila perilaku yang diwajibkan rusak.

Findings:

- id: F1  
  severity: medium  
  rule: SR-BR2, SR-BR3  
  path: `apps/api/internal/modules/auth/service.go:549`  
  evidence: `recordEnd` meneruskan `s.now()` ke `InsertAndPush`. `notify/push.go:110` memakai tanggal itu untuk memilih versi `notification.push_types`. Jika `GENERAL` mulai aktif pada 27 Desember, keputusan Postgres pada 27 Desember dan host pada 26 Desember menghasilkan notifikasi tanpa job push.  
  fix: Teruskan waktu keputusan refresh ke `recordEnd`. Gunakan tanggal bisnis dari waktu tersebut untuk memilih konfigurasi push. Uji kedua jam pada sisi berbeda dari tengah malam.

- id: F2  
  severity: medium  
  rule: SR-BR4  
  path: `apps/api/internal/modules/auth/service.go:278`  
  evidence: Untuk token terbaca yang barisnya sudah dibersihkan, `rowGone` hanya memanggil `GetAccountEmail`. Kueri di `auth/queries.sql:74` membaca email tanpa status. Akun `SUSPENDED` yang masih ada mendapat `SESSION_ENDED`, padahal kontrak menetapkan `UNAUTHORIZED` untuk akun nonaktif. Kedua pembacaan baris token memakai helper ini.  
  fix: Periksa status akun saat mengklasifikasikan baris yang hilang. Uji akun aktif, nonaktif, dan terhapus untuk jalur sebelum dan sesudah penguncian.

- id: F3  
  severity: medium  
  rule: SR-BR5  
  path: `apps/api/internal/modules/me/sessions.go:219`  
  evidence: Jika sesi berakhir saat verifikasi kata sandi dan kata sandinya salah, fungsi langsung mengembalikan `PASSWORD_INCORRECT`. Hanya cabang kata sandi benar yang memeriksa sesi melalui `SetSessionReauth`. Tes di `me/sessions_test.go:258` juga hanya mengirim kata sandi benar.  
  fix: Periksa status sesi milik akun setelah verifikasi gagal sebelum memilih kode 401. Uji sesi yang berakhir selama reauth dengan kedua hasil verifikasi.

- id: F4  
  severity: medium  
  rule: SR-AC11, T02  
  path: `apps/api/internal/modules/me/sessions_test.go:248`  
  evidence: Tes reauth dan `me/password_test.go:229` menerbitkan token dengan `iat` satu jam lalu. TTL tes adalah 900 detik, dan `EncryptAccess` menetapkan `exp = iat + TTL`. Kedua token sudah kedaluwarsa 45 menit sebelum permintaan. Menghapus pemeriksaan stamp tetap menghasilkan 401 yang diharapkan.  
  fix: Gunakan token yang masih berlaku dan buktikan token lolos guard sebelum stamp ditulis. Kirim kembali token yang sama setelah penulisan stamp.

- id: F5  
  severity: medium  
  rule: SR-AC4a, SR-BR2, T01  
  path: `apps/api/internal/modules/auth/sr_decision_test.go:125`  
  evidence: Tes memasukkan nilai yang sudah dibulatkan melalui `c.decision`. Pecahan `.0004` dan `.0006` hanya masuk ke jam host. Tes pembacaan produksi pada baris 245–249 juga menerima hasil pemotongan ke milidetik. Mengganti `math.Round` dengan pemotongan tetap meloloskan kedua tes, tetapi mengubah hasil batas `.0006`. Callback di `auth/main_test.go:179` juga tidak menghitung panggilan.  
  fix: Masukkan kedua pecahan sebelum langkah pembulatan produksi. Pastikan hasilnya 200 dan 401 sesuai SR-AC4a. Hitung pembacaan jam keputusan untuk rotasi dan retry grace.

- id: F6  
  severity: medium  
  rule: SR-AC10, T02  
  path: `apps/api/internal/modules/me/password_test.go:216`  
  evidence: Tes perubahan kata sandi memakai `e.token("a1")`. Helper di `me/main_test.go:279` membuat token tanpa `Fid`. `ReadAuthState` di `platform/db/queries.sql:14` menganggap keluarga kosong selalu hidup. GET yang menghasilkan 200 pada baris 221 tidak membuktikan keluarga refresh selamat setelah kata sandi salah.  
  fix: Gunakan sesi dengan keluarga dan baris refresh aktif. Setelah `PASSWORD_INCORRECT`, buktikan refresh dari keluarga yang sama masih berhasil.

- id: F7  
  severity: medium  
  rule: G06, SR-BR5  
  path: `apps/api/internal/modules/settings/service_change_decide.go:339`  
  evidence: Ketiga pemeriksaan membuang error `VerifyPassword`, termasuk `me/profile.go:208` dan `me/sessions.go:219`. Hash tersimpan yang rusak menghasilkan `(false, error)` di `platform/auth/password.go:65`. Klien kemudian mendapat `PASSWORD_INCORRECT` bahkan ketika masukan pengguna benar.  
  fix: Tangani error verifikasi secara eksplisit. Bedakan kegagalan internal dari hasil perbandingan `(false, nil)` dan pertahankan respons publik generik untuk kegagalan internal.

- id: F8  
  severity: low  
  rule: SR-AC7, T01  
  path: `apps/api/internal/modules/auth/sr_end_tx_test.go:119`  
  evidence: Trigger pada `river_job` menguji kegagalan setelah notifikasi berhasil ditulis, sesuai N3. SR-AC7 juga menyebut kegagalan INSERT notifikasi itu sendiri. Kedua kegagalan keluar dari cabang berbeda di `notify/push.go:104` dan `:119`.  
  fix: Pertahankan tes River. Tambahkan kasus kegagalan INSERT `notifications` dengan pemeriksaan rollback dan retry yang sama.

- id: F9  
  severity: low  
  rule: SR-BR1, T01  
  path: `apps/api/migrations/auth_sessions_test.go:276`  
  evidence: Tes rollback masih menjalankan `GREATEST(sessions_revoked_at, clock_timestamp())`. Runbook di `docs/modules/auth/data.md:192` memakai `sessions_revoked_at + interval '1 millisecond'`. Baris 199 menyebut operasi idempoten, meski pengulangan menaikkan stamp lagi. Pemeriksaan jumlah baris tidak membedakan kedua rumus.  
  fix: Selaraskan SQL tes dengan runbook. Gunakan stamp awal di masa depan dan periksa nilai sesudah setiap eksekusi. Jelaskan efek pengulangan terhadap stamp.

Coverage: **[Certain]** Saya memeriksa delapan berkas produksi s1, SR-BR1–5, SR-AC1–11 termasuk AC4a dan AC7a, catatan N0–N5, serta tes dan helper terkait. Untuk idempotensi, dua refresh paralel dengan T1 dan `attemptId` yang sama memakai satu T2. Untuk race, transaksi mengambil `LockAccountSessions`, lalu membaca ulang JTI sebelum mutasi. Untuk N+1, penutupan satu keluarga memakai pembaruan berbasis himpunan. Pembuatan job memakai `InsertManyTx` pada transaksi yang sama. Jalur rotasi dan grace masing-masing memanggil `DecisionTime` sekali setelah penguncian. `IssuedAtFrom` tidak membaca jam Postgres lagi. F1 menyangkut pembacaan terpisah atas jam host.

Limitations: Review ini bersifat statis pada `d5d0830d`. Saya tidak menjalankan tes atau gate, tidak memverifikasi regenerasi sqlc, dan tidak melakukan QA black-box BFF.

### Slice s2

Verdict: REVISE  
Summary: [Certain] Jalur produksi mengambil waktu keputusan setelah lock akun dan membulatkannya dengan `math.Round`. Namun, tes tetap dapat lulus jika pembulatan berubah menjadi pemotongan atau pembacaan jam terjadi dua kali. Pada jalur `REUSE`, keputusan untuk mengirim push masih memakai jam host.

Findings:

- id: F1
  severity: medium
  rule: SR-BR2, SR-BR3
  path: apps/api/internal/modules/auth/service.go:549
  evidence: `recordEnd` meneruskan `s.now()` ke `InsertAndPush`. Di `notify/push.go:127`, waktu itu menentukan versi pengaturan push. Jika Postgres sudah memasuki tanggal pengaktifan `GENERAL` tetapi host masih sehari sebelumnya, notifikasi tersimpan tanpa job push yang diwajibkan.
  fix: Teruskan waktu keputusan refresh ke `recordEnd`. Uji `REUSE` dengan tanggal host dan Postgres di sisi berbeda dari tanggal pengaktifan push.

- id: F2
  severity: medium
  rule: SR-AC4a, T01
  path: apps/api/internal/modules/auth/sr_decision_test.go:125
  evidence: Tes memasukkan `.000` dan `.001` langsung sebagai waktu keputusan. Hanya jam host menerima `.0004` dan `.0006`. Mengganti `math.Round(ms)` dengan `int64(ms)` juga lolos pemeriksaan produksi pada baris 245–251 karena hasilnya tetap milidetik bulat dalam rentang yang diterima.
  fix: Masukkan pecahan milidetik sebelum langkah pembulatan produksi. Periksa `revoked_at` saat rotasi, lalu periksa hasil retry `.0004` → 200 dan `.0006` → `401 SESSION_REUSE`.

- id: F3
  severity: medium
  rule: SR-BR2, D14, T07
  path: apps/api/internal/modules/auth/main_test.go:179
  evidence: Jam tes mengembalikan nilai tetap tanpa menghitung panggilan. Dua panggilan `decide` dalam satu refresh menghasilkan nilai identik. Tes paralel juga memakai jam tetap, sehingga pengambilan waktu sebelum menunggu lock dapat lolos.
  fix: Catat jumlah dan urutan pembacaan jam pada transaksi refresh. Uji rotasi dan grace secara terpisah. Tahan lock akun dan pastikan pembacaan tunggal terjadi setelah lock diperoleh.

- id: F4
  severity: medium
  rule: SR-BR2, T02
  path: apps/api/internal/modules/auth/main_test.go:180
  evidence: `prodRead` memanggil `devicesession.DecisionTime` dari harness. `RegisterWithRefreshHook` tetap mengganti jam bawaan layanan. Jika `newService` kembali memakai jam host, tes bernama `ProductionReadIsRoundedToTheMillisecond` tetap menggunakan Postgres dan dapat lulus.
  fix: Pasang rute melalui `auth.Register` untuk tes produksi. Pertahankan selisih 48 jam pada `Deps.Now` agar kesalahan pemilihan jam terlihat.

- id: F5
  severity: medium
  rule: SR-BR2, T01
  path: apps/api/internal/modules/auth/devicesession_test.go:253
  evidence: Tes batas absolut mengatur `e.clk`, dan harness memakai jam yang sama sebagai waktu keputusan. Jika hanya pembanding `absoluteEnd` kembali memakai jam host, tes batas tetap lulus. Pada SR-AC5, kedua jam masih jauh sebelum batas absolut.
  fix: Gunakan dua kasus dengan token yang masih aktif. Tempatkan waktu keputusan 1 ms sebelum batas dan host setelah batas, lalu balik posisinya. Periksa 200 dan `401 SESSION_ABSOLUTE_EXPIRED`.

- id: F6
  severity: medium
  rule: SR-BR4
  path: apps/api/internal/modules/auth/service.go:278
  evidence: `rowGone` hanya membaca email. Setelah cleanup menghapus baris token milik akun `SUSPENDED`, akun masih memiliki email. Fungsi mengembalikan `401 SESSION_ENDED`, sedangkan SR-BR4 menetapkan 401 tanpa kode sesi untuk akun nonaktif.
  fix: Baca status akun saat menangani baris yang hilang. Uji token terbaca milik akun aktif, nonaktif, dan terhapus dengan baris refresh yang sudah hilang.

- id: F7
  severity: low
  rule: SR-AC5, T06
  path: apps/api/internal/modules/auth/sr_decision_test.go:144
  evidence: `base` berada satu jam di depan waktu nyata. Login menyimpan `last_seen_at = base`, tetapi insert T1 memakai default database untuk `created_at`. Tes hanya mengubah `expires_at`. Dua waktu awal yang harus sama dalam SR-AC5 berbeda sekitar satu jam.
  fix: Tetapkan `created_at = base` dan `expires_at = base + 7 hari` pada T1. Pastikan `last_seen_at` juga sama dengan `base`.

- id: F8
  severity: low
  rule: T06
  path: apps/api/internal/modules/auth/sr_token_row_test.go:36
  evidence: Hook penghapusan menjalankan `DELETE FROM refresh_tokens` dan `DELETE FROM auth_sessions` tanpa filter. Kedua perintah juga menghapus sesi lain dalam database tes paket. Pola yang sama muncul pada baris 25–26 dan 47.
  fix: Batasi penghapusan dengan JTI atau `family_id` milik sesi yang dibuat oleh tes.

- id: F9
  severity: low
  rule: -
  path: apps/api/internal/modules/auth/export_test.go:22
  evidence: `RegisterWithDecisionClock` tidak memiliki pemanggil. Harness memasang jam melalui `RegisterWithRefreshHook`, yang sudah menerima parameter `decide`.
  fix: Hapus helper yang tidak dipakai dan sesuaikan komentar `RegisterWithRefreshHook`.

Coverage: [Certain] Saya memeriksa empat berkas slice s2, SR-BR2, SR-AC3–5, T8/N2, serta jalur terkait di `auth`, `devicesession`, dan `notify`. Untuk idempotensi, tes dua retry T1 dengan attempt yang sama memeriksa satu JTI pengganti dan tepat dua baris keluarga. Untuk race, layanan membaca ulang T1 setelah `pg_advisory_xact_lock` dalam transaksi yang sama. Untuk N+1, pengakhiran keluarga dengan banyak token memakai satu `UPDATE`; dua pembacaan T2 pada jalur grace berjumlah tetap.

Limitations: Review statis pada `d5d0830d`. Sesuai permintaan, saya tidak menjalankan tes atau gate. Hasil RED/GREEN, keluaran race detector, dan kesesuaian berkas hasil generator sqlc tidak diverifikasi.

### Slice s3

Verdict: REVISE  
Summary: [Certain] Akun nonaktif dapat menerima kode 401 yang salah setelah cleanup. Keputusan membuat job push saat `REUSE` juga masih bergantung pada jam host API.

Findings:

- id: F1
  severity: medium
  rule: SR-BR4
  path: apps/api/internal/modules/auth/service.go:278
  evidence: `rowGone` memakai `GetAccountEmail`, yang hanya membaca email berdasarkan ID. Setelah cleanup menghapus token akun `SUSPENDED`, email masih ditemukan. Respons menjadi `SESSION_ENDED`, sehingga BFF dapat menampilkan pemberitahuan kedaluwarsa.
  fix: Baca status akun saat menangani row yang hilang. Kembalikan `UNAUTHORIZED` untuk akun nonaktif atau hilang. Tambahkan kasus cleanup untuk akun `SUSPENDED`.

- id: F2
  severity: medium
  rule: SR-BR2, SR-BR3
  path: apps/api/internal/modules/auth/service.go:549
  evidence: `recordEnd` meneruskan `s.now()` ke `InsertAndPush`. `push.go:110` memakai waktu itu untuk memilih versi `notification.push_types`. Jika `GENERAL` mulai berlaku pada hari keputusan Postgres, host yang masih menunjukkan kemarin dapat melewatkan job. Tes SR-AC6 memasok `at` untuk kedua jam.
  fix: Teruskan waktu keputusan dari `decideRefresh` ke `recordEnd`. Uji pengaturan push yang mulai berlaku di antara tanggal host dan tanggal keputusan.

- id: F3
  severity: medium
  rule: SR-BR3, SR-AC6, D03
  path: apps/api/internal/modules/auth/sr_end_tx_test.go:119
  evidence: Tes menggagalkan insert `river_job`. Jika log `REUSE` dipindahkan setelah commit, SR-AC6 tetap melihat satu log. SR-AC7 juga tetap melihat nol log karena insert job gagal sebelum commit. Tes kegagalan log pada baris 159 hanya mencakup tiga alasan lain.
  fix: Tambahkan kasus `REUSE` dengan trigger gagal pada `logging_activities`. Periksa 500, T2 tetap aktif, serta nol log, notifikasi, dan job. Setelah trigger dilepas, ulangi T1 dan periksa satu dari masing-masing.

- id: F4
  severity: medium
  rule: SR-BR4, T02
  path: apps/api/internal/modules/auth/sr_end_tx_test.go:208
  evidence: Tabel kasus menyediakan `c.code`, tetapi retry hanya memeriksa status 401. Respons `SESSION_ENDED` untuk `ACCOUNT_INACTIVE` tetap lolos. Tes lama pada `devicesession_test.go:624` juga melewatkan pemeriksaan kode karena `wantError` menerima string kosong.
  fix: Isi kode kasus `ACCOUNT_INACTIVE` dengan `UNAUTHORIZED`. Gunakan `wantError` dengan `c.code` untuk ketiga kasus retry.

- id: F5
  severity: medium
  rule: SR-BR2, SR-AC4a
  path: apps/api/internal/modules/auth/sr_decision_test.go:125
  evidence: Tes memasok hasil pembulatan melalui `c.decision`. Mengganti `math.Round` produksi dengan pemotongan tetap meloloskan kasus `.0006`. Tes produksi pada baris 245 hanya memeriksa kelipatan milidetik dan rentang waktu. Dua pembacaan melalui jam uji yang tetap juga menghasilkan nilai identik.
  fix: Uji konversi produksi dengan input mentah `.0004` dan `.0006`. Hitung pemanggilan pembaca waktu untuk setiap keputusan rotasi, grace, dan akhir sesi. Harapkan tepat satu.

- id: F6
  severity: low
  rule: SR-AC7
  path: docs/reviews/2026-12-26-session-persistence-retro-defects-be-security.md:67
  evidence: Laporan menyatakan “no session lives longer because of it”. SR-AC7 justru memeriksa bahwa T2 tetap aktif setelah rollback. Jika klien memakai T2 sebelum T1 diajukan ulang, rotasi biasa masih dapat berhasil.
  fix: Catat bahwa permintaan T1 mendapat 500 dan keluarga token tetap aktif. Jelaskan bahwa pengajuan ulang T1 dapat mengakhiri sesi setelah penulisan berhasil.

Coverage: [Certain] Saya memeriksa keempat file slice s3 pada `d5d0830d`, SR-AC6–SR-AC9, dua perubahan tes lama, serta jalur terkait pada service, SQL, River, dan tes waktu. Untuk idempotensi, pengajuan ulang setelah `REUSE` membaca alasan tersimpan sebelum `recordEnd`. Untuk race, refresh membaca ulang token setelah `LockAccountSessions` dalam transaksi yang melakukan mutasi. Untuk N+1, pencabutan keluarga memakai satu `UPDATE` meskipun keluarga memiliki banyak token. Jalur keputusan inti memanggil `DecisionTime` sekali dan memakai `math.Round`. Query `iat` rotasi dan grace memakai waktu tersebut tanpa membaca ulang jam Postgres.

Limitations: Review bersifat statis. Sesuai instruksi, saya tidak menjalankan tes atau gate. Hasil runtime, QA BFF, dan file store hasil sqlc tidak diverifikasi.

### Slice s4

Verdict: REVISE  
Summary: [Certain] Dua tes SR-AC11 mendapat 401 karena token sudah kedaluwarsa sebelum pemeriksaan stamp. Tes perubahan kata sandi juga melewatkan kelangsungan sesi, dan dua jalur refresh dapat menghasilkan keputusan yang berbeda dari aturan SR.

Findings:

- id: F1
  severity: medium
  rule: T02, SR-AC11
  path: apps/api/internal/modules/me/sessions_test.go:248
  evidence: Tes reauth dan `me/password_test.go:229` memakai `iat` satu jam lalu. TTL fixture hanya 900 detik (`me/main_test.go:189`). Kedua token sudah kedaluwarsa 45 menit. `guard.go:121` menolaknya sebelum `ReadAuthState`. Menghapus penulisan stamp dari kedua tes tetap menghasilkan 401 `UNAUTHORIZED`.
  fix: Pakai token berumur satu menit dengan keluarga aktif. Buktikan token mendapat 200 sebelum penulisan stamp, lalu periksa 401 `UNAUTHORIZED` sesudahnya.

- id: F2
  severity: medium
  rule: T02, SR-AC10
  path: apps/api/internal/modules/me/password_test.go:216
  evidence: `e.token("a1")` tidak mengisi `Fid`, dan tes tidak membuat sesi. `platform/db/queries.sql:14` menganggap keluarga kosong selalu aktif. GET pada baris 221 tetap bisa menjawab 200 jika jalur kata sandi salah mencabut keluarga pemanggil yang memiliki `Fid`.
  fix: Gunakan `sessionsEnv(t)`. Kirim PATCH dan GET dengan token `famA` yang sama. Periksa juga bahwa `famA` belum berakhir dan masih memiliki refresh row aktif.

- id: F3
  severity: medium
  rule: T01, SR-AC1, SR-AC2
  path: apps/api/internal/platform/devicesession/stamp_test.go:80
  evidence: Kedua `stamp_test.go` memberikan `iat` langsung ke `ReadAuthState` untuk menyimpulkan 401 atau 200. Tes SR-AC2 memanggil `IssuedAt` tanpa login. Regresi yang mengubah `iat` saat token diterbitkan dapat lolos. Tes login di `auth/claims_test.go:138` hanya memeriksa batas bawah, sehingga `R + 3 ms` juga lolos.
  fix: Untuk tiap penulis stamp, gunakan token nyata dengan `iat = R + 1 ms`. Periksa 401 setelah stamp, lalu login. Periksa klaim tepat `R + 2 ms` dan respons 200 pada rute terlindungi.

- id: F4
  severity: low
  rule: SR-AC1, SR-AC2
  path: apps/api/internal/platform/devicesession/stamp_test.go:28
  evidence: Kedua fixture menghitung R dari `time.Now()` pada host Go. Jika Postgres maju 90 detik, R berada 30 detik di belakang Postgres. Penulis stamp yang benar kemudian gagal memenuhi ekspektasi tes.
  fix: Tetapkan R dengan `clock_timestamp() + interval '1 minute'` di Postgres. Ambil nilai tersimpan melalui `RETURNING sessions_revoked_at` untuk ekspektasi kedua tes.

- id: F5
  severity: medium
  rule: SR-BR2, SR-BR3
  path: apps/api/internal/modules/auth/service.go:549
  evidence: Saat `REUSE`, `recordEnd` memberi `s.now()` kepada `InsertAndPush`. `notify/push.go:127` memakai tanggal itu untuk memilih versi pengaturan push. Jika host masih di tanggal sebelumnya saat `GENERAL` mulai berlaku, transaksi dapat menyimpan notifikasi tanpa job yang diwajibkan.
  fix: Teruskan waktu keputusan dari `decideRefresh` ke `recordEnd`. Uji perubahan versi pengaturan saat tanggal host dan tanggal keputusan berbeda.

- id: F6
  severity: medium
  rule: SR-BR4
  path: apps/api/internal/modules/auth/service.go:278
  evidence: `rowGone` hanya membaca email. Untuk token terbaca milik akun `SUSPENDED` yang refresh row-nya sudah dibersihkan, kueri berhasil dan baris 282 mengembalikan `SESSION_ENDED`. `docs/modules/auth/api.md:70` menetapkan 401 tanpa kode sesi untuk akun nonaktif.
  fix: Baca status akun saat menangani row yang hilang. Uji akun aktif, nonaktif, dan terhapus dengan token terbaca pada jalur sebelum dan sesudah penguncian.

- id: F7
  severity: medium
  rule: T01, SR-BR2, SR-AC4a
  path: apps/api/internal/modules/auth/sr_decision_test.go:125
  evidence: Tes memasukkan waktu keputusan yang sudah dibulatkan. Pecahan `.0004` dan `.0006` hanya masuk sebagai waktu host. Tes produksi pada baris 245–252 menerima pembulatan ke bawah dan tidak menghitung panggilan clock. Mengganti `math.Round` dengan pemotongan milidetik tetap memenuhi kedua pemeriksaan.
  fix: Uji jalur pembulatan produksi dengan input tetap `.0004` dan `.0006`. Hitung panggilan clock per refresh dan periksa tepat satu panggilan pada rotasi serta retry.

Coverage: Kelima berkas tes s4, SR-BR1–SR-BR5, SR-AC1–2/4a/10–11, catatan N0–N5, katalog backend, dan checklist CODE serta keamanan. Untuk idempotensi, retry T1 dengan attempt yang sama memakai kembali JTI T2 tanpa insert baru. Untuk race, dua refresh pada akun yang sama mengambil `LockAccountSessions`, lalu membaca ulang T1 dalam transaksi sebelum memutuskan. Untuk N+1, pencabutan keluarga memperbarui seluruh refresh row dengan satu `UPDATE`. Pada rotasi dan grace, jalur produksi membaca satu `DecisionClock` setelah penguncian, membulatkannya dengan `math.Round`, lalu memakai `IssuedAtFrom` tanpa pembacaan clock tambahan.

Limitations: Tinjauan statis pada `d5d0830d`. Sesuai permintaan, saya tidak menjalankan tes atau gate. Pemeriksaan lintas slice terbatas pada jalur yang mendukung temuan dan skenario integritas di atas.

## Dispositions (deduplicated)

| Item | Findings | Decision | Fix dispatch |
|---|---|---|---|
| A | s1-F1, s2-F1, s3-F2, s4-F5 | Accepted (medium) | fix 1: `recordEnd` takes the refresh decision time for `InsertAndPush`; test with push settings that start between the host date and the decision date |
| B | s1-F2, s2-F6, s3-F1, s4-F6 | Accepted (medium) | fix 1: the "row gone" paths read the account status; inactive or missing → 401 with no session code; tests active, inactive, missing, before and after the lock |
| C | s1-F3 | Accepted (medium) | fix 1: a failed password check reads the session state first; an ended session answers `SESSION_ENDED`; test both verify results |
| I | s1-F7 | Accepted (medium) | fix 1: a `VerifyPassword` error is an internal error (500, generic text), not `PASSWORD_INCORRECT`, on the three routes |
| D | s1-F4, s4-F1 | Accepted (medium) | fix 2: SR-AC11 tests use a live token that answers 200 before the stamp |
| E | s1-F5, s2-F2, s2-F3, s3-F5, s4-F7 | Accepted (medium) | fix 2: test the production rounding with raw .0004 and .0006 inputs; count the decision clock reads (exactly one per rotation and per grace), after the lock |
| F | s2-F4 | Accepted (medium) | fix 2: the production-read test mounts the routes through `auth.Register` with `Deps.Now` 48 h off |
| G | s2-F5 | Accepted (medium) | fix 2: absolute end boundary with the decision time and the host on different sides, both orders |
| H | s1-F6, s4-F2 | Accepted (medium) | fix 2: the password-change test uses a session with a family and proves the family still refreshes |
| O | s3-F3 | Accepted (medium) | fix 2: `REUSE` with a failing activity insert: 500, T2 live, 0 rows, then 1 of each after the retry |
| P | s3-F4 | Accepted (medium) | fix 2: SR-AC7a retries assert the code per reason |
| R | s4-F3 | Accepted (medium) | fix 2: stamp tests use real tokens, a protected route, and the exact login `iat` R + 2 ms |
| J | s1-F8 | Accepted (low) | fix 2: SR-AC7 also with a failing `notifications` insert |
| K | s1-F9 | Accepted (low) | fix 2: `apps/api/migrations/auth_sessions_test.go` rollback SQL uses the SR-BR1 formula (ownership exception for this test file only) |
| L | s2-F7 | Accepted (low) | fix 2: SR-AC5 fixture sets `created_at` and `expires_at` from `base` |
| M | s2-F8 | Accepted (low) | fix 2: scope the test deletes to the test's family or JTI |
| N | s2-F9 | Accepted (low) | fix 2: remove the unused `RegisterWithDecisionClock` |
| Q | s3-F6 | Accepted (low) | fix 2: the security evidence states that T1 gets 500 and the family stays live after the rollback |
| S | s4-F4 | Accepted (low) | fix 2: R comes from the Postgres clock (`clock_timestamp() + 1 minute`, `RETURNING`) |

Candidate lessons: weak tests that pass with the defect (E, D, H, R) — the plan Verification named the tests but not the mutation each must catch.
