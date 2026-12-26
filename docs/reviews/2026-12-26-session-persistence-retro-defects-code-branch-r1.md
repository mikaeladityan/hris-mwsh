# CODE review r1 — session persistence retro defects, whole branch

- Reviewed commit: `2eb36d80` (diff `f88b809e..2eb36d80`, code only: contract YAML, production Go, tests)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: CODE, whole branch, seven slices in parallel (s1–s2 contract and production code, s3–s7 tests)
- Verdict: REVISE in s1, s4, s7; APPROVED in s2, s3, s5, s6

## Reviewer replies (verbatim)

### Slice 1

Verdict: REVISE  
Summary: **[Certain]** Deskripsi refresh menyatakan bahwa setiap 401 menjelaskan alasan sesi berakhir. Kalimat berikutnya mencantumkan beberapa 401 yang tidak menunjukkan bahwa sesi telah berakhir. Kontrak perlu membedakan kedua hasil itu agar sesuai dengan SR-BR4.

Findings:
- id: F1
  severity: medium
  rule: SR-BR4
  path: packages/contract/openapi/paths/auth.yaml:117
  evidence: Kalimat “A 401 carries a stable `code` that names why the session ended” juga mencakup permintaan tanpa token. Untuk kasus itu, paragraf yang sama menetapkan `UNAUTHORIZED`, tanpa alasan sesi berakhir.
  fix: Ganti kalimat pembuka dengan “When the API can determine why the session ended, the 401 response includes the corresponding session code.” Pertahankan daftar kasus `UNAUTHORIZED`.

Coverage: **[Certain]** Saya memeriksa konsistensi teks OpenAPI dalam cuplikan terhadap SR-BR4 dan SR-BR5.

Limitations: Saya tidak dapat mengaudit implementasi keamanan autentikasi, rotasi token, atau pencabutan sesi. Cuplikan ini tidak memuat assertion pengujian. Kesesuaian handler dan cakupan SR-AC1 hingga SR-AC11 belum terverifikasi.

### Slice 2

Verdict: APPROVED  
Summary: [Certain] Pada irisan 2/7 di commit `2eb36d80`, kode dan pesan respons yang diperiksa sesuai dengan OpenAPI. Dua tes dapat tetap lulus dengan perilaku lama, tetapi tes pendamping memeriksa regresi terkait. Tidak ada temuan high atau medium pada irisan ini.

Findings:

- id: F1  
  severity: low  
  rule: SR-BR2 / SR-AC4  
  path: `apps/api/internal/modules/auth/sr_decision_test.go:104`  
  evidence: Saat rotasi, jam host tertinggal 2 detik. Saat percobaan ulang, tes menyamakan jam host dengan waktu keputusan. Implementasi baru menghitung 60,001 detik dan implementasi lama menghitung 62,001 detik. Keduanya memenuhi `wantError(..., "SESSION_REUSE", ...)` dan `wantSessionEnded(..., "REUSE")`.  
  fix: Atur jam host saat percobaan ulang agar menunjukkan selang kurang dari 60 detik sejak rotasi menurut jam host. Pertahankan selang waktu keputusan 60,001 detik dan ekspektasi `401 SESSION_REUSE`.

- id: F2  
  severity: low  
  rule: SR-BR3 / SR-AC6  
  path: `apps/api/internal/modules/auth/sr_end_tx_test.go:106`  
  evidence: Tes memeriksa alasan `REUSE`, jumlah aktivitas, notifikasi, dan job setelah respons selesai. Penulisan lama setelah commit juga memenuhi semua assertion ketika setiap insert berhasil. SR-AC7 sudah membedakan perilaku lama melalui rollback.  
  fix: Untuk membuktikan klaim “dalam commit yang sama” pada jalur sukses, bandingkan `xmin` baris sesi, aktivitas, notifikasi, dan job dalam fixture ini.

Coverage: [Certain] Review mencakup SR-BR1–SR-BR5, respons OpenAPI, dan assertion berikut.

- **SR-AC1–2:** Kedua penulis menyimpan `R + 1 ms`. Token sebelumnya berubah dari 200 menjadi 401. Login berikutnya menghasilkan `iat = R + 2 ms` dan mendapat 200.
- **SR-AC3–5:** Pada 59,5 detik, tes menuntut 200 dan JTI pengganti yang sama. SR-AC4a menuntut 200 pada 60,000 detik dan `SESSION_REUSE` pada 60,001 detik. Tes pembulatan terpisah memeriksa pecahan 0,4 dan 0,6 ms. SR-AC5 menuntut 200 saat host maju 25 jam.
- **SR-AC6–7a:** `recordEnd` menerima `tx` milik `Refresh` untuk aktivitas, notifikasi, dan job. SR-AC7 memeriksa 500, T2 tetap aktif, dan nol baris efek samping setelah kegagalan. Percobaan berikutnya menghasilkan masing-masing satu baris. SR-AC7a memeriksa rollback dan tepat satu aktivitas dengan alasan yang sesuai.
- **SR-AC8–9:** Assertion membedakan `SESSION_ENDED` dari `UNAUTHORIZED`, memeriksa pesan, serta menghitung baris refresh dan sesi yang tetap aktif ketika klaim berbeda.
- **SR-AC10–11:** Ketiga rute menuntut `401 PASSWORD_INCORRECT` untuk sandi salah, lalu menggunakan token yang sama untuk mendapat 200. Tes reauth dengan token lama dan sandi benar menuntut `401 UNAUTHORIZED`. Pesan perubahan sandi tetap `Current password is incorrect`.
- **Aturan backend:** Ketiga pemanggil `VerifyPassword` meneruskan kesalahan verifikasi. Perubahan pada irisan ini tidak menambahkan kueri dalam loop atau impor lintas modul.

Limitations: Verdict berlaku untuk irisan 2/7. Saya memeriksa kode dan assertion secara statis. Sesuai permintaan, saya tidak menjalankan tes. Tampilan pemberitahuan `expired` di BFF belum diverifikasi melalui QA black box.

### Slice 3

Verdict: APPROVED  
Summary: [Certain] Pada slice 3 commit `2eb36d80`, assertion SR-AC3 dan SR-AC8 membedakan perilaku baru dari perilaku lama. Ada dua temuan ringan dan tidak ada temuan tinggi atau sedang.

Findings:

- id: F1  
  severity: low  
  rule: SR-BR4  
  path: packages/contract/openapi/paths/auth.yaml:118  
  evidence: Deskripsi menjanjikan `SESSION_ENDED` saat baris hilang. Kalimat berikutnya menjanjikan `UNAUTHORIZED` untuk akun hilang atau nonaktif. Kedua kondisi dapat terjadi bersamaan. `rowGone` dan `TestCodeR1B_RowGoneAnswersByAccountStatus` menetapkan bahwa status akun menentukan hasilnya.  
  fix: Nyatakan bahwa baris yang hilang menghasilkan `SESSION_ENDED` hanya untuk akun aktif. Terapkan kualifikasi yang sama pada deskripsi `Unauthorized` di `components/responses.yaml`.

- id: F2  
  severity: low  
  rule: Coding guidelines §6  
  path: apps/api/internal/modules/auth/main_test.go:187  
  evidence: `newEnvWithDeps` mengganti pemanggilan `RegisterWithVerifier` dengan `RegisterWithRefreshHook`. Pada commit ini, satu-satunya referensi `RegisterWithVerifier` di `apps/api` adalah deklarasinya sendiri.  
  fix: Hapus helper `RegisterWithVerifier` yang kehilangan pemanggilnya.

Coverage: [Certain] SR-AC3 memeriksa HTTP 200 pada 59,5 detik dan membandingkan JTI token respons dengan JTI T2. SR-AC8 memeriksa HTTP 401, kode `SESSION_ENDED`, dan pesan `Refresh token not recognized`. Tes cleanup juga memeriksa jumlah token tetap nol. Tes status akun memeriksa `UNAUTHORIZED` untuk akun hilang atau nonaktif pada kedua jalur pembacaan. Tes tanggal push memeriksa tepat satu pekerjaan fan-out saat konfigurasi mulai berlaku pada tanggal keputusan. Tes galat pembacaan T2 memeriksa `errors.Is(err, boom)` dan `len(tx.writes) == 0`.

Limitations: Putusan berlaku untuk slice 3. Potongan ini tidak memuat seluruh assertion SR-BR1 sampai SR-BR5 atau seluruh jalur transaksi produksi. Pemeriksaan bersifat statis. Sesuai permintaan, tes tidak dijalankan.

### Slice 4

Verdict: REVISE  
Summary: **[Certain]** Dua tes batas waktu dapat lulus meski perilaku yang hendak dibedakan masih salah. Tes penguncian juga dapat memulai pembersihan sebelum goroutine selesai.

Findings:

- id: F1  
  severity: medium  
  rule: SR-BR2 / SR-AC4a  
  path: apps/api/internal/modules/auth/sr_decision_test.go:130  
  evidence: Tes memasukkan `c.decision` yang sudah dibulatkan. Nilai mentah 400 dan 600 mikrodetik hanya masuk ke jam host. Implementasi yang memotong pecahan milidetik pada pembacaan waktu keputusan tetap dapat meluluskan kedua kasus. Pemeriksaan `iat.Nanosecond() % time.Millisecond` di baris 276 juga menerima hasil pemotongan.  
  fix: Uji operasi pembulatan produksi dengan kedua nilai mentah. Periksa bahwa 400 mikrodetik menjadi 0 ms dan 600 mikrodetik menjadi 1 ms. Pertahankan pemeriksaan respons pada kedua batas.

- id: F2  
  severity: medium  
  rule: SR-BR2 / SR-AC4  
  path: apps/api/internal/modules/auth/sr_decision_test.go:104  
  evidence: Saat percobaan ulang, kedua jam menunjukkan `d + 60.001 s`. Dengan perilaku lama, rotasi tercatat pada `d − 2 s`, sehingga selisihnya `62.001 s`. Respons `401 SESSION_REUSE` dan alasan akhir `REUSE` tetap memenuhi kedua asersi.  
  fix: Pertahankan waktu keputusan pada `d + 60.001 s`. Atur jam host percobaan ulang ke `d + 57 s`. Selisih menurut jam host lama menjadi 59 detik, sehingga kedua perilaku menghasilkan respons berbeda.

- id: F3  
  severity: medium  
  rule: G06  
  path: apps/api/internal/modules/auth/sr_decision_test.go:363  
  evidence: Setelah goroutine dimulai, `t.Fatal` pada baris 370 atau 375 melewati `<-done`. Rollback tertunda kemudian melepas kunci. Goroutine dapat melanjutkan permintaan saat pembersihan fixture sudah berjalan.  
  fix: Beri permintaan konteks yang dapat dibatalkan. Pada setiap jalur keluar, lepaskan kunci, batalkan permintaan bila masih berjalan, dan tunggu goroutine sebelum membersihkan fixture.

- id: F4  
  severity: low  
  rule: G06  
  path: apps/api/internal/modules/auth/sr_decision_test.go:357  
  evidence: `_ = tx.Rollback(context.Background())` membuang setiap galat tanpa komentar. G06 mensyaratkan alasan untuk rollback yang sengaja mengabaikan galat setelah kegagalan.  
  fix: Abaikan `pgx.ErrTxClosed` setelah transaksi selesai. Laporkan galat rollback lain melalui `t.Errorf`.

Coverage: **[Certain]** SR-AC3 memeriksa HTTP 200 dan kesamaan JTI dengan T2. SR-AC4 memeriksa kode respons dan alasan akhir. SR-AC4a memeriksa respons pada dua batas. SR-AC5 memeriksa HTTP 200 saat jam host maju 25 jam. Untuk SR-BR2, `wantTime` membandingkan waktu tersimpan dan `iat` dengan waktu yang diharapkan. Penghitung memeriksa satu pembacaan per kasus serta nol pembacaan selama kunci ditahan. Polling `pg_locks` menunggu perubahan status kunci, sehingga D09 tentang kueri per baris tidak berlaku.

Limitations: Putusan berlaku untuk potongan 4 pada `2eb36d80`. Potongan ini tidak memuat pasangan OpenAPI dan handler untuk mencocokkan kode serta pesan. Isi tes transaksi SR-BR3 juga belum terlihat. SR-BR1, SR-BR4, dan SR-BR5 berada di luar potongan ini. Sesuai permintaan, tes tidak dijalankan.

### Slice 5

Verdict: APPROVED  
Summary: [Certain] Untuk cuplikan 5 pada `2eb36d80`, tidak ada temuan tinggi atau sedang. SR-AC6 memeriksa hasil akhir, sedangkan SR-AC7 memeriksa apakah seluruh perubahan dibatalkan ketika salah satu penulisan gagal.

Findings:

- id: F1  
  severity: low  
  rule: SR-BR3 / SR-AC6  
  path: apps/api/internal/modules/auth/sr_end_tx_test.go:106  
  evidence: Setelah `refreshAt` selesai, tes menghitung satu entri aktivitas, satu notifikasi, dan satu pekerjaan push yang merujuk ID notifikasi. Semua asersi itu tetap lulus jika penulisan terpisah berhasil setelah commit, sebelum respons dikembalikan. SR-AC7 sudah membedakan perilaku tersebut melalui pemeriksaan rollback.  
  fix: Perjelas komentar SR-AC6 bahwa tes ini memeriksa jumlah dan keterkaitan hasil. Rujuk SR-AC7 sebagai pemeriksaan atomisitas.

Coverage: [Certain] Pada SR-AC7, setiap kegagalan insert harus menghasilkan 500. `wantReuseEndWritesNothing` memeriksa sesi, identitas T2, dan nol entri aktivitas, notifikasi, serta pekerjaan push. Setelah percobaan ulang, `wantReuseEndRows(..., 1)` memeriksa satu dari masing-masing. Pada SR-AC7a, ketiga kasus memeriksa 500, sesi tetap terbuka, dan satu baris keluarga tetap aktif. Setelah percobaan ulang, tes memeriksa tepat satu `LOGOUT` dengan deskripsi alasan yang sesuai. Pada SR-AC8, `wantError` memeriksa 401 `SESSION_ENDED` beserta pesan untuk setiap kasus. Pada bagian SR-AC9 yang terlihat lengkap, `wantNoSessionCode` memeriksa 401 `UNAUTHORIZED` beserta pesan. Kode tersebut sesuai dengan deskripsi OpenAPI untuk kasus terkait. Import yang terlihat mengarah ke `platform`. Loop pembersihan menjalankan tiga pernyataan tetap sehingga tidak membentuk kueri N+1.

Limitations: Putusan berlaku untuk cuplikan 5. Cuplikan berakhir sebelum asersi kasus perbedaan keluarga pada SR-AC9. SR-AC1–5, SR-AC10–11, dan implementasi handler berada di luar cuplikan. Kesesuaian pesan aktual handler serta perilaku BFF belum terverifikasi. Tes tidak dijalankan sesuai instruksi.

### Slice 6

Verdict: APPROVED  
Summary: **[Certain]** Kode respons yang diperiksa pada irisan 6 sesuai dengan OpenAPI. Ada satu duplikasi pengujian dengan tingkat keparahan rendah.

Findings:

- id: F1  
  severity: low  
  rule: SR-BR5  
  path: apps/api/internal/modules/me/sessions_test.go:260  
  evidence: Tes ini mengulang subtes `right password` di `sr_code_r1_test.go:10`. Keduanya memakai `sessionsEnv`, menghapus baris `famA`, lalu memeriksa respons 401 `SESSION_ENDED` dengan kata sandi yang benar.  
  fix: Satukan kedua kasus dalam tes tabel untuk SR-BR5. Pertahankan subtes kata sandi benar dan salah.

Coverage: Untuk SR-AC1, tes RBAC memeriksa `stamp == R + 1 ms` dan perubahan respons dari 200 ke 401 untuk token yang sama. Untuk SR-AC2, tes memeriksa `iat == R + 2 ms` dan respons 200. Kedua pemeriksaan waktu itu membedakan hasil baru dari nilai lama `R`. Untuk SR-AC9, asersi memeriksa pesan `Refresh token not recognized`, jumlah baris aktif, serta respons kredensial BFF `401 UNAUTHORIZED` dengan pesan `BFF credential required`. Untuk SR-AC10, ketiga rute memeriksa kode literal `PASSWORD_INCORRECT` dan keberhasilan permintaan berikutnya dengan token yang sama. Pesan perubahan kata sandi `Current password is incorrect` juga cocok antara `me.yaml:169` dan `profile.go:214`. Untuk SR-AC11, tes reautentikasi memeriksa 200 sebelum perubahan stamp dan `401 UNAUTHORIZED` sesudahnya dengan kata sandi benar.

Limitations: Putusan ini berlaku untuk kesesuaian kontrak dan asersi yang diperiksa pada irisan 6. Irisan ini tidak memuat implementasi transaksi SR-BR3, seluruh kasus waktu SR-BR2, atau penulis stamp `devicesession`. Saya tidak menjalankan tes atau melakukan audit kerentanan autentikasi.

### Slice 7

Verdict: REVISE  
Summary: **[Certain]** Tes rollback membandingkan dua waktu dengan presisi berbeda. Akibatnya, tes dapat gagal meskipun PostgreSQL menyimpan nilai yang benar menurut SR-BR1.

Findings:
- id: F1  
  severity: medium  
  rule: SR-BR1  
  path: apps/api/migrations/auth_sessions_test.go:320  
  evidence: `accStamp.Before(clockBefore)` membandingkan `TIMESTAMPTZ(3)` dengan hasil `SELECT clock_timestamp()` yang masih berpresisi mikrodetik. Misalnya, pembacaan awal pada `.000100` dan penulisan pada `.000400` menghasilkan stamp tersimpan `.000`. Assertion menolak nilai itu karena `.000` mendahului `.000100`.  
  fix: Baca batas bawah dengan `SELECT clock_timestamp()::timestamptz(3)` agar PostgreSQL membulatkan kedua nilai pada presisi yang sama.

Coverage: Pada slice 7, saya memeriksa perbandingan waktu di tes rollback dan assertion `TimeFromEpochMS`. Pemeriksaan `got.UnixMilli() != c.want` membedakan pembulatan dari pemotongan pada kasus `.6` dan `.999`. Pemeriksaan `got.Nanosecond()%1_000_000 != 0` mendeteksi sisa pecahan milidetik.

Limitations: Saya tidak melakukan audit keamanan operasional terhadap autentikasi, pencabutan sesi, atau kecukupan tes kontrol tersebut. Slice ini tidak memuat teks OpenAPI atau implementasi handler untuk mencocokkan respons. Sesuai permintaan, saya tidak menjalankan tes.

## Dispositions

| ID | Decision | Fix 4 |
|---|---|---|
| s1-F1 (medium), s3-F1 (low) | Accepted | `auth.yaml` refresh 401 text: "When the API can tell why the session ended, the 401 carries the session code"; the gone-row case answers `SESSION_ENDED` only for an active account (also in `components/responses.yaml`); regenerate |
| s4-F2 (medium), s2-F1 (low) | Accepted | SR-AC4: the host clock at the retry is d + 57 s while the decision time is d + 60.001 s, so the old host-clock code would answer 200 |
| s4-F3 (medium) | Accepted | the lock test cancels the request on every exit path, releases the lock, and waits for the goroutine before the cleanup |
| s7-F1 (medium) | Accepted | the rollback SQL test reads the lower bound as `clock_timestamp()::timestamptz(3)` |
| s4-F1 (medium) | Rejected | `apps/api/internal/platform/devicesession/decision_time_test.go` (`TestTimeFromEpochMSRoundsToTheNearestMillisecond`, fix 2a `65157cdb`) feeds raw .4 and .6 fractions to the production conversion that `DecisionTime` calls; a truncation fails it. The slice did not include that file |
| s4-F4 (low) | Accepted | ignore only `pgx.ErrTxClosed` on the rollback; report other errors with `t.Errorf` |
| s2-F2, s5-F1 (low) | Accepted | SR-AC6 comment: it checks the counts and the links; SR-AC7 is the atomicity check |
| s3-F2 (low) | Accepted | remove the unused `RegisterWithVerifier` |
| s6-F1 (low) | Accepted | merge the duplicate right-password case into the SR-BR5 table test |

Candidate lessons: none new.
