# Design review r1 — session persistence retro defects (refresh core)

- Reviewed commit: `2ac806d6` (base `staging` `f88b809e`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN, two slices in parallel (s1: the docs diff; s2: the code coverage)
- Fix commit: `ac424c27`

## Reviewer reply, slice 1 (verbatim)

Verdict: REVISE  
Summary: **[Certain]** Perhitungan pada SR-AC1–SR-AC5 benar untuk waktu yang dicantumkan. Revisi diperlukan karena dokumen memberi instruksi berbeda tentang sesi mana yang dicabut, kapan audit dikomit, dan kode 401 mana yang diterima klien.

Findings:

- id: F1
  severity: high
  rule: SR-BR1, SP-BR5, D14
  path: docs/modules/auth/flow.md:278
  evidence: “Every writer above stamps” juga mencakup *remote end* dan *reuse* pada baris 275–276. Kedua baris itu hanya mencabut satu keluarga sesi. Stamp akun ikut membatalkan access token perangkat lain.
  fix: Sebutkan peristiwa yang menulis stamp akun secara eksplisit. Pertahankan cakupan satu keluarga untuk *remote end* dan *reuse*. Cantumkan kedua penulis SQL, `devicesession/queries.sql:83` dan `rbac/queries.sql:394`.

- id: F2
  severity: high
  rule: SR-BR3, SP-BR5, SP-BR20, J02
  path: docs/modules/auth/flow.md:276
  evidence: Tabel menempatkan notifikasi dan aktivitas `REUSE` di kolom “After commit”. Baris 219–222 dan keputusan Q9 mewajibkan keduanya masuk transaksi yang mengakhiri sesi. Mengikuti tabel mempertahankan M7.
  fix: Pindahkan entri aktivitas, baris notifikasi, dan penjadwalan push yang memenuhi syarat ke kolom transaksi. Pengiriman push oleh worker terjadi setelah commit.

- id: F3
  severity: medium
  rule: SR-BR1, D13, D14
  path: docs/modules/auth/README.md:1067
  evidence: “Never earlier than the Postgres clock” salah untuk jam mentah. Dengan stamp sebelumnya `.000` dan jam `.0104`, rumus menghasilkan stamp tersimpan `.010`. Selain itu, `flow.md:279` menjanjikan stamp *lebih besar* daripada `iat`, sedangkan SR-AC1 membuktikan `.001 = .001`.
  fix: Nyatakan perbandingan pada presisi milidetik tersimpan. Gunakan `iat <= stamp` untuk token lama dan `iat > stamp` untuk token baru. Bedakan jaminan kenaikan 1 ms oleh kedua penulis SQL dari jaminan trigger `GREATEST(OLD, NEW)`, yang mengizinkan nilai sama.

- id: F4
  severity: medium
  rule: SR-BR2, D14
  path: docs/modules/auth/flow.md:214
  evidence: Desain menjanjikan satu pembacaan jam. Jalur rotasi dan grace tetap diarahkan ke aturan `iat` di `data.md:70–72`. Keduanya memanggil `IssuedAt` di `auth/service.go:445` dan `:481`. Query `devicesession/queries.sql:36` membaca `clock_timestamp()` lagi.
  fix: Tentukan cara menghitung `iat` rotasi dan grace dari waktu keputusan yang sudah dibaca serta stamp akun. Gunakan waktu yang sama dalam pengujian batas. Pertahankan aturan penerbitan token login.

- id: F5
  severity: medium
  rule: SR-BR2, SP-BR6
  path: docs/modules/auth/flow.md:215
  evidence: `refresh_tokens.revoked_at` bertipe `TIMESTAMP(3)` (`00001_hris_init.sql:121`). Jika rotasi terjadi tepat pada `.000`, waktu retry mentah `60.0004 s` melewati batas. Waktu retry yang dibulatkan menjadi `60.000 s` masih mendapat grace. Kedua implementasi lolos contoh `60.000` dan `60.001`.
  fix: Tentukan presisi waktu keputusan sebelum menyimpan dan membandingkannya. Tambahkan satu contoh pecahan milidetik yang membedakan kedua hasil tersebut.

- id: F6
  severity: medium
  rule: SR-BR4, SP-BR17, ADR 0032
  path: docs/modules/auth/README.md:1070
  evidence: SR-BR4 menjanjikan alasan sesi untuk setiap token terbitan API. `api.md:70` mengecualikan akun tersuspensi. `auth/service.go:319–320` juga menggabungkan baris hilang dengan `sub` atau `fid` yang tidak cocok. Pada baris 478–479, akun hilang atau tidak aktif menghasilkan `UNAUTHORIZED`. Sesi yang sudah berakhir memakai pemetaan alasan tersimpan pada baris 333–335.
  fix: Tetapkan hasil terpisah untuk baris hilang sebelum dan setelah lock, klaim tidak cocok, akun hilang atau tidak aktif, dan sesi yang sudah berakhir. Selaraskan BR, tabel API, dan OpenAPI. Batasi “refresh row” pada baris token yang disajikan. T2 yang hilang saat pemeriksaan grace sudah memiliki hasil `SESSION_REUSE` menurut SP-BR6.

- id: F7
  severity: medium
  rule: SR-BR4, ADR 0032
  path: docs/modules/auth/api.md:70
  evidence: “A missing body token … keeps 401” mengabaikan cookie. Untuk body `{}` dan cookie yang valid, `auth/handler.go:63–71` mengambil token dari cookie. Sebaliknya, kredensial BFF yang ditolak menghasilkan 401 `UNAUTHORIZED` sebelum token diperiksa (`middleware/bff.go:36–47`).
  fix: Definisikan token hilang sebagai token yang tidak tersedia dari body maupun cookie. Cantumkan penolakan kredensial BFF secara terpisah dari keputusan sesi.

- id: F8
  severity: medium
  rule: SR-BR5, ADR 0032
  path: docs/modules/auth/api.md:72
  evidence: Tabel mengarahkan implementasi dan pengujian ke `POST /api/app/me/password`. Operasi yang tersedia adalah `PATCH` pada `packages/contract/openapi/paths/me.yaml:163–164`. Dokumen yang sama sudah memakai `PATCH` pada baris 128.
  fix: Gunakan `PATCH /api/app/me/password` pada tabel perubahan dan pada pengujian SR-AC10.

- id: F9
  severity: medium
  rule: SR-BR5, H06, ADR 0032
  path: docs/modules/auth/api.md:71
  evidence: Kolom “Error codes after the change” untuk reauth hanya mencantumkan `PASSWORD_INCORRECT` dan `UNAUTHORIZED`. Jika sesi berakhir saat pemeriksaan kata sandi, `me/sessions.go:230–233` mengembalikan 401 `SESSION_ENDED`.
  fix: Pertahankan `SESSION_ENDED` pada operasi reauth. Tulis daftar per operasi agar “same as above” tidak menyalin kasus khusus reauth ke dua operasi lain.

- id: F10
  severity: medium
  rule: SR-BR3, SP-BR20, S02
  path: docs/modules/auth/README.md:1084
  evidence: SR-AC6 dan SR-AC7 hanya menguji `REUSE` serta kegagalan insert notifikasi. Implementasi yang tetap mencatat `IDLE`, `ABSOLUTE`, atau `ACCOUNT_INACTIVE` setelah commit masih dapat lulus keduanya. `auth/service.go:240–245` mengenal keempat alasan tersebut.
  fix: Tambahkan kriteria untuk kegagalan penulisan aktivitas pada akhir sesi selain `REUSE`. Verifikasi rollback terhadap sesi dan keluarga token. Untuk `REUSE`, periksa juga nol entri aktivitas dan nol notifikasi segera setelah rollback, sebelum retry.

- id: F11
  severity: medium
  rule: SR-BR1, D14
  path: docs/modules/auth/README.md:1079
  evidence: SR-AC1 membutuhkan dua waktu Postgres yang hanya berjarak `0.0001 s`. Mekanisme pengaturan jam di `flow.md:217–218` hanya berlaku untuk keputusan refresh. Mekanisme itu tidak mengendalikan jam SQL pada penulis stamp. Satu pengujian perubahan peran juga dapat lulus saat hanya satu dari dua query stamp diperbaiki.
  fix: Tetapkan fixture deterministik untuk kedua query. Misalnya, tetapkan stamp awal sedikit di depan jam database, lalu periksa hasil tepat `R + 1 ms` melalui setiap penulis. Periksa penolakan token pada batas sama dengan stamp.

- id: F12
  severity: medium
  rule: SR-BR4, SP-BR17
  path: docs/modules/auth/README.md:1086
  evidence: SR-AC8 mengharapkan halaman login menampilkan `expired` sesudah cleanup, tetapi tidak menetapkan bahwa BFF masih memiliki token untuk dikirim. `flow.md:243` menetapkan TTL pada waktu kedaluwarsa refresh. SR-AC9 menugaskan pengamatan halaman login kepada *service test* Go.
  fix: Pisahkan pemeriksaan respons API dari pemeriksaan notice. Untuk QA SR-AC8, siapkan sesi BFF yang masih dapat mengirim token lama. Untuk SR-AC9, verifikasi `UNAUTHORIZED` di API dan ketiadaan notice melalui pemetaan BFF atau QA.

- id: F13
  severity: low
  rule: SR-BR3, J02, ADR 0034
  path: docs/modules/auth/flow.md:220
  evidence: Dokumen dan Q9 menyebut `InsertTx`. `notify/push.go:102–119` menulis baris notifikasi, memeriksa konfigurasi push, lalu memakai `InsertManyTx` hanya jika push aktif dan jenisnya diizinkan.
  fix: Sebutkan bahwa notifikasi dalam aplikasi wajib untuk `REUSE`. Jelaskan bahwa job push bersyarat dan memakai `InsertManyTx` dalam transaksi yang sama.

- id: F14
  severity: low
  rule: SR-BR2
  path: docs/modules/auth/README.md:1083
  evidence: Selisih 7 hari 1 jam pada SR-AC5 mengasumsikan waktu penggunaan terakhir tersimpan pada hari 10 pukul 12.00. Jika penulis sebelumnya juga maju 25 jam, ia menyimpan hari 11 pukul 13.00. Host yang sama kemudian melihat selisih 6 hari.
  fix: Nyatakan nilai awal `last_seen_at`, waktu pembuatan dan kedaluwarsa token, serta host mana yang maju. Tetapkan batas absolut sesudah waktu pengujian.

- id: F15
  severity: low
  rule: SR-BR5
  path: docs/modules/auth/README.md:1058
  evidence: “All five items change the refresh path of `auth/service.go`” bertentangan dengan inventaris M24. Pemeriksaan kata sandi berada di `me/sessions.go:221`, `me/profile.go:209`, dan `settings/service_change_decide.go:341`.
  fix: Pisahkan perubahan jalur refresh, kedua penulis stamp SQL, dan tiga operasi pemeriksaan kata sandi dalam uraian cakupan.

- id: F16
  severity: low
  rule: "-"
  path: docs/modules/auth/README.md:1157
  evidence: Serah terima masih menyebut nama kode salah kata sandi, mekanisme pengaturan jam pengujian, dan teks kontrak sebagai “open items”. Q8 sudah menetapkan `PASSWORD_INCORRECT`. `flow.md:217` dan `api.md:75` juga sudah memuat keputusan desain.
  fix: Tandai daftar itu sebagai kondisi saat serah terima SA. Tautkan keputusan ARC berikutnya dan sebutkan hanya hal yang masih perlu diselesaikan.

Coverage: **[Certain]** Saya memeriksa lima SR-BR, sebelas SR-AC, Q1–Q9, status desain, batas cabang A/B/C, aturan SP yang diminta, dan keputusan SOP. Hasil hitung contoh adalah `.001`, `.002`, `59.5 s` versus `61.5 s`, `60.001 s`, serta `6 hari` versus `7 hari 1 jam` dengan kondisi F14. Mekanisme jam setelah lock memungkinkan SP-AC3, SP-AC4, SP-AC7, dan SP-AC7a menggunakan waktu tetap. Saya juga memeriksa kedua query stamp, jalur keputusan 401 refresh, operasi kata sandi, dan penulisan aktivitas serta notifikasi pada commit `2ac806d6`.

Limitations: Review bersifat statis pada tahap DESIGN. Saya tidak mengubah file atau menjalankan tes, gate, maupun QA browser. Perilaku runtime dan hasil implementasi belum diverifikasi.

## Reviewer reply, slice 2 (verbatim)

Verdict: REVISE  
Summary: [Certain] Desain mencakup kedua penulis stamp di aplikasi dan menyediakan jam uji untuk empat batas SP. Namun, kontrak belum menentukan semua respons 401, dan dokumen memberi dua instruksi berbeda untuk transaksi `REUSE`.

Findings:

- id: F1  
  severity: medium  
  rule: SR-BR4, ADR 0032  
  path: docs/modules/auth/api.md:70  
  evidence: Pada `service.go:319–320`, satu kondisi menangani dua keadaan. Baris refresh bisa hilang setelah lock, atau baris masih ada tetapi `account_id` atau `family_id` berbeda dari klaim. Kasus kedua lolos `ReadRefresh`, sehingga kategori token hilang dan token tak terbaca sama-sama tidak cocok.  
  fix: Pisahkan kedua keadaan. Tetapkan `SESSION_ENDED` untuk baris hilang. Tentukan respons generik untuk ketidakcocokan klaim, lalu uji bahwa sesi pada baris tersebut tetap utuh.

- id: F2  
  severity: medium  
  rule: SR-BR3, SR-BR4, SP-BR20  
  path: docs/modules/auth/README.md:1070  
  evidence: SR-BR4 menjanjikan kode alasan untuk token terbitan API. Namun, `api.md:70` menetapkan `UNAUTHORIZED` untuk akun tersuspensi. Pada rotasi, `service.go:434–437` mengakhiri sesi dengan `ACCOUNT_INACTIVE`. Pada percobaan ulang dalam masa tenggang, `service.go:474–479` hanya menolak permintaan. Keduanya memakai `invalidCredentials()` dan juga menangani `pgx.ErrNoRows`.  
  fix: Selaraskan SR-BR4 dengan pengecualian akun. Nyatakan hasil untuk rotasi, percobaan ulang, dan sesi yang sudah berakhir. Uji kode 401, status sesi, dan jumlah entri aktivitas pada setiap jalur.

- id: F3  
  severity: medium  
  rule: SR-BR3, SP-BR5, SP-BR20, J02  
  path: docs/modules/auth/flow.md:276  
  evidence: Tabel menempatkan notifikasi dan aktivitas `REUSE` di kolom “After commit”. Baris 219–222 mengharuskan keduanya ditulis dalam transaksi refresh. Implementasi yang mengikuti tabel akan mempertahankan M7.  
  fix: Pindahkan entri aktivitas, baris notifikasi, dan penjadwalan push bersyarat ke kolom transaksi. Tempatkan pengiriman push oleh worker di kolom setelah commit.

- id: F4  
  severity: medium  
  rule: SR-BR1, D13, D14  
  path: docs/modules/auth/data.md:192  
  evidence: README:1028–1032 mengidentifikasi kedua penulis aplikasi. Namun, SQL rollback operasional masih memakai `GREATEST(sessions_revoked_at, clock_timestamp())`. Dengan stamp `.001`, token terakhir ber-`iat` `.002`, dan jam `.0012`, SQL itu menyimpan `.001`. Menghentikan API mencegah penerbitan berikutnya, tetapi tidak mengubah `iat` yang sudah terbit.  
  fix: Terapkan rumus SR-BR1 pada SQL rollback. Periksa bahwa token terakhir ikut dicabut ketika stamp sebelumnya sudah mendahului jam Postgres.

- id: F5  
  severity: medium  
  rule: SR-BR2, D14  
  path: docs/modules/auth/flow.md:214  
  evidence: Rotasi dan percobaan ulang memanggil `IssuedAt` pada `service.go:445` dan `:481`. Untuk akun yang ada, helper membaca `clock_timestamp()` lagi melalui `devicesession/queries.sql:36`. Selain itu, `InsertRefreshToken` mengabaikan `created_at`. Kolom itu memakai `CURRENT_TIMESTAMP`, sedangkan `service.go:353–357` membacanya untuk menentukan batas idle. Mengganti `s.now()` saja masih menyisakan dua sumber waktu di luar fungsi jam uji.  
  fix: Gunakan waktu keputusan setelah lock untuk menghitung `iat` bersama stamp akun dan untuk mengisi `created_at` pada rotasi. Pertahankan pembacaan `created_at` untuk baris lama. Uji rotasi dan percobaan ulang dengan waktu keputusan tetap.

- id: F6  
  severity: medium  
  rule: SR-BR2, SP-BR6  
  path: docs/modules/auth/flow.md:215  
  evidence: `clock_timestamp()` dapat memuat mikrodetik, sedangkan `refresh_tokens.revoked_at` memakai `TIMESTAMP(3)`. Rotasi pada `12:00:00.0004` tersimpan sebagai `12:00:00.000`. Percobaan ulang tepat 60 detik kemudian menghasilkan selisih `60.0004` detik jika waktu keputusan dibandingkan langsung. Hasilnya `SESSION_REUSE`, padahal batas 60 detik bersifat inklusif.  
  fix: Tentukan presisi waktu keputusan sebelum penyimpanan dan perbandingan. Tambahkan pasangan waktu dengan pecahan milidetik yang sama, berjarak tepat 60 detik.

- id: F7  
  severity: low  
  rule: SR-BR1, D14  
  path: docs/modules/auth/flow.md:278  
  evidence: Frasa “always later than the `iat`” bertentangan dengan SR-AC1. Contoh itu menghasilkan stamp `.001` dan `iat` `.001`. Selain itu, SR-BR1 menjanjikan stamp tidak pernah lebih awal dari jam Postgres. Jika jam `.0104` menentukan hasil, `TIMESTAMPTZ(3)` menyimpan `.010`.  
  fix: Nyatakan kedua batas pada presisi penyimpanan. Stamp minimal sama dengan `iat` sebelumnya dan minimal 1 ms setelah stamp sebelumnya.

- id: F8  
  severity: low  
  rule: SR-BR4, ADR 0032  
  path: docs/modules/auth/api.md:70  
  evidence: “A missing body token … keeps 401” juga mencakup permintaan dengan cookie refresh yang valid. Pada `handler.go:64–69`, handler membaca cookie ketika kolom token tidak ada di body. Permintaan tersebut dapat menghasilkan 200.  
  fix: Definisikan token hilang sebagai token yang tidak tersedia dari body maupun cookie. Bedakan kasus itu dari permintaan dengan cookie valid pada kriteria uji rute.

- id: F9  
  severity: low  
  rule: J02, ADR 0034  
  path: docs/modules/auth/flow.md:221  
  evidence: Dokumen menamai `InsertTx`. Implementasi `notify/push.go:103–120` menulis baris notifikasi, lalu memanggil `InsertManyTx` hanya ketika konfigurasi mengaktifkan push untuk tipe tersebut.  
  fix: Sebutkan `InsertManyTx` dan syarat penjadwalannya. Pertahankan satu baris notifikasi untuk `REUSE` ketika push nonaktif.

Coverage: [Certain] Saya menelusuri kedua penulis SQL aplikasi, SQL rollback, keputusan 401 sebelum dan sesudah lock, rotasi, serta percobaan ulang. Saya membedakan akhir sesi baru dari pembacaan sesi yang sudah berakhir. Fungsi jam uji pada `flow.md:217–218` memungkinkan SP-AC3, SP-AC4, SP-AC7, dan SP-AC7a menggunakan waktu tetap. Hitungan contoh SR-AC1 sampai SR-AC5 benar untuk angka yang diberikan.

Limitations: Review statis slice 2 pada `2ac806d6`. Sesuai permintaan, saya tidak mengubah berkas dan tidak menjalankan tes atau gate.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| s1-F1 (high) | Accepted | `flow.md` names the stamping events and both SQL writers; remote end and reuse write no stamp (SR-BR1) |
| s1-F2 (high), s2-F3 | Accepted | The Reuse row of the events table moves the activity, the in-app notification, and the push job into the transaction; the worker sends the push |
| s1-F3, s2-F7 | Accepted | SR-BR1 states both bounds at stored precision: `iat <= stamp` before, `iat > stamp` after; the trigger keeps the larger value |
| s1-F4, s2-F5 | Accepted | SR-BR2 and `flow.md`: the decision time also sets the new row `created_at` and `iat = max(decision time, stamp + 1 ms)`; no second clock read; login keeps its read |
| s1-F5, s2-F6 | Accepted | The decision time is rounded to the millisecond; new SR-AC4a with the 12:00:00.0004 / 12:01:00.0004 and .0006 pair |
| s1-F6, s2-F1, s2-F2 | Accepted | SR-BR4 lists each outcome: row or session gone → `SESSION_ENDED`; ended session → stored reason; no code for no token, unreadable token, claim mismatch (row untouched), missing or inactive account, refused BFF credential |
| s1-F7, s2-F8 | Accepted | "No token" means none in the body and none in the cookie |
| s1-F8 | Accepted | `PATCH /api/app/me/password` in SR-BR5 and `api.md` |
| s1-F9 | Accepted | The reauth keeps `SESSION_ENDED`; one code list per operation |
| s1-F10 | Accepted | New SR-AC7a for `IDLE`, `ABSOLUTE`, `ACCOUNT_INACTIVE`; SR-AC7 checks 0 entries and 0 notifications after the rollback |
| s1-F11 | Accepted | SR-AC1 sets R 1 minute ahead of the clock and runs each writer; the result is exactly R + 1 ms and the token at `iat` = stamp answers 401 |
| s1-F12 | Accepted | SR-AC8 splits the API answer (service test) from the notice (QA black box with a live BFF record); SR-AC9 leaves the notice to the existing BFF mapping test |
| s1-F13, s2-F9 | Accepted | `InsertManyTx`, only when push is on for the type; the in-app row is always written |
| s1-F14 | Accepted | SR-AC5 states `last_seen_at`, the refresh row times, the absolute end, and that only this refresh runs on the fast host |
| s1-F15 | Accepted | Weak points name the three areas: refresh path, two SQL writers, three password checks |
| s1-F16 | Accepted | The SA hand-off says the open items were decided in design and links them |
| s2-F4 | Accepted | The security-rollback SQL in `data.md` uses the SR-BR1 formula |

Candidate lessons: none new; the findings are design gaps fixed in this round.
