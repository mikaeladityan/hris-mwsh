# CODE review r2 — session persistence retro defects, track be

- Reviewed commit: `84eefff3` (delta `d5d0830d..84eefff3`: fix 1, fix 2a, fix 2b)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: CODE (per track), round 2, five slices in parallel, then one production slice with a mapping table
- First run: four slices answered BLOCKED and the fifth judged only part of its items. The reviewer declined to "evaluate
  whether the tests detect weaknesses of the authentication controls". Treated as unread (L004). The author rephrased the
  prompt as ordinary review against the documented behavior and reran all slices. The first run's output stays in
  `/tmp/sp-retro/cr2/r1.md`–`r5.md` (not committed).
- Verdict: production items A, B, C, I APPROVED (mapping slice); tests REVISE (slices 3, 4, 5)

## Reviewer replies of the rerun (verbatim)

### Slice 1

Verdict: APPROVED  
Summary: **[Certain]** Untuk item A, notifikasi memakai waktu keputusan refresh. Untuk bagian produksi item E, `DecisionTime` memakai fungsi pembulatan yang sama dengan yang disebut dalam disposisi. Persetujuan ini terbatas pada dua perubahan tersebut.

Findings:
- Nihil.

Coverage:
- **A** — `endSession` menyimpan waktu keputusan melalui `at: now`. Kemudian `recordEnd` meneruskannya melalui `s.pusher.InsertAndPush(ctx, tx, st.at, []string{accountID},`. Cuplikan ini tidak memuat asersi pemilihan versi pengaturan push.
- **E** — `return TimeFromEpochMS(ms), nil` menghubungkan `DecisionTime` ke `return time.UnixMilli(int64(math.Round(ms)))`. Cuplikan ini tidak memuat asersi untuk masukan pecahan, jumlah pembacaan jam, atau urutannya terhadap penguncian.

Limitations: Saya tidak menilai B, C, dan I karena ketiganya meminta peninjauan keamanan operasional atas autentikasi dan sesi. Item lainnya berada di luar cuplikan. Tidak ada pengujian yang dijalankan.

### Slice 2

Verdict: APPROVED  
Summary: [Certain] Tidak ada temuan high atau medium pada slice 2 di commit `84eefff3`. Ada dua temuan low pada fixture tes.

Findings:

- id: F1  
  severity: low  
  rule: F  
  path: apps/api/internal/modules/auth/main_test.go:197  
  evidence: Tes F kini memakai `auth.Register`. Tidak ada tes yang mengaktifkan `prodRead`, tetapi fixture masih menyimpan flag dan menjalankan `if prodRead.Load()` pada setiap pembacaan jam.  
  fix: Hapus field `prodRead`, inisialisasinya, cabang `Load()`, dan komentar terkait. Pertahankan penghitung `decides`.

- id: F2  
  severity: low  
  rule: L  
  path: apps/api/internal/modules/auth/sr_decision_test.go:150  
  evidence: Komentar menyatakan `expires_at` berada pada hari ke-10. Baris 151 mengisinya dengan `base.Add(7*24*time.Hour)`, tujuh hari setelah `created_at`.  
  fix: Nyatakan bahwa `created_at` dan `last_seen_at` memakai `base`, sedangkan `expires_at` memakai `base + 7 hari`.

Coverage:

- **A** — `service.go:552` meneruskan `st.at` ke `InsertAndPush`. Di `sr_code_r1_test.go:51–54`, versi push mulai berlaku pada tanggal keputusan, sehari setelah tanggal host. Asersi pembeda ada di baris 61, `n != 1` untuk jumlah job fan-out. Dengan tanggal host, jumlahnya nol. Baris 58 memeriksa jumlah notifikasi.
- **B** — `service.go:310` dan `:359` memanggil `rowGone` pada kedua jalur. `sr_code_r1_test.go:30` dan `:39` memanggil `wantError(..., c.code, ...)`. Tabel baris 14–16 menetapkan `SESSION_ENDED` untuk akun aktif dan `UNAUTHORIZED` untuk akun nonaktif atau hilang. `main_test.go:310` membandingkan kode respons persis.
- **E** — `main_test.go:183` menjalankan `decides.Add(1)`. `sr_decision_test.go:336` memeriksa `reads != 1` untuk setiap kasus, termasuk rotasi dan percobaan ulang dalam masa tenggang. Baris 373 dan 384 mensyaratkan nol pembacaan selama lock ditahan dan satu setelah dilepas. `decision_time_test.go:27` membandingkan hasil pembulatan input mentah dengan nilai harapan. Kasus `base + 0.6` pada baris 20 akan gagal jika nilainya dipotong.
- **F** — `sr_decision_test.go:241` memakai `auth.Register(mux, d)`. Baris 251 memasang `Deps.Now` dengan selisih −48 jam. Asersi rentang PostgreSQL pada baris 266 berlaku untuk `last_seen_at`, `revoked_at`, `created_at`, dan `iat` melalui baris 271, 272, 274, dan 279. Waktu host berada di luar rentang itu.
- **L** — `sr_decision_test.go:151–152` mengisi `created_at`, `expires_at`, dan `last_seen_at` dari `base`. Baris 157 mensyaratkan HTTP 200 ketika waktu keputusan masih dalam batas tujuh hari dan waktu host sudah melewatinya.
- **M** — `sr_code_r1_test.go:21–22` membatasi kedua penghapusan data sesi dengan `WHERE family_id = $1`. Ini perubahan cakupan fixture. Asersi responsnya ada di baris 30 dan 39.
- **N** — Deklarasi `RegisterWithDecisionClock` dihapus dari `export_test.go`. Tidak ada referensi Go yang tersisa di `apps/api`. Perubahan ini tidak memerlukan asersi runtime.

Limitations: Pemeriksaan bersifat statis. Tes tidak dijalankan sesuai permintaan. Untuk E, saya membaca lanjutan fungsi setelah batas cuplikan dan tes pembulatan sebagai konteks. Verdict ini hanya mencakup slice 2.

### Slice 3

Verdict: REVISE  
Summary: **[Certain]** Item O masih terbuka. Tes membuktikan satu baris keluarga tetap aktif setelah rollback, tetapi belum membuktikan baris itu milik T2.

Findings:

- id: F1  
  severity: medium  
  rule: O  
  path: apps/api/internal/modules/auth/sr_end_tx_test.go:120  
  evidence: `reuseState` membuang hasil rotasi pada baris 81. Assertion `family_id = $1 AND revoked_at IS NULL` pada baris 120 hanya menghitung baris. Tes akan tetap lolos jika baris aktif diganti dengan baris lain dalam keluarga yang sama dan T1 tetap menghasilkan `SESSION_REUSE`.  
  fix: Simpan JTI T2 dari hasil rotasi. Setelah rollback, bandingkan JTI satu-satunya baris aktif dengan JTI tersebut sebelum mencoba ulang T1.

- id: F2  
  severity: low  
  rule: E  
  path: apps/api/internal/modules/auth/sr_decision_test.go:366  
  evidence: `locktype = 'advisory' AND NOT granted` menerima penunggu advisory lock mana pun dalam database pengujian. Jika operasi lain sedang menunggu, tes dapat melepas lock sebelum refresh mencapai lock akun.  
  fix: Batasi kueri `pg_locks` ke kunci dua bagian yang diambil transaksi pada baris 358, termasuk namespace dan kunci akun `acc`.

Coverage:

- **E** — `sr_decision_test.go:333` memeriksa status setiap kasus. Baris 336, `if reads != 1`, memeriksa tepat satu pembacaan untuk rotasi dan grace retry. Baris 373 memeriksa nol pembacaan selama lock ditahan. Baris 384 memeriksa tepat satu setelah dilepas. F2 menyangkut cara tes mengenali penunggu.
- **G** — `sr_decision_test.go:415` memasukkan kedua waktu melalui `e.refreshAt(t1, attemptX, c.decision(abs), c.host(abs))`. Baris 417 memeriksa 200 dan 401 untuk dua urutan waktu yang berlawanan. Baris 421–422 memeriksa `SESSION_ABSOLUTE_EXPIRED` dan alasan `ABSOLUTE`. Penggunaan waktu host akan membalik hasil yang diharapkan.
- **J/O** — `sr_end_tx_test.go:143` mencakup `"notifications"` dan `"logging_activities"`. Baris 151 memeriksa 500. Baris 117 memeriksa sesi masih terbuka. Baris 123 dan 160 menetapkan jumlah masing-masing keluaran menjadi nol setelah rollback dan satu setelah percobaan ulang. Assertion jumlah berada pada baris 129, 132, dan 135. Baris 157 dan 159 memeriksa `SESSION_REUSE` dan alasan `REUSE`. F1 menyangkut identitas T2.
- **P** — `sr_end_tx_test.go:216` memanggil `wantError(t, e.refreshAt(token, attemptY, at, at), 401, "UnauthorizedError", c.code, "")`. Baris 180, 189, dan 195 menetapkan `SESSION_IDLE_EXPIRED`, `SESSION_ABSOLUTE_EXPIRED`, dan `UNAUTHORIZED`. Kode yang tertukar akan menggagalkan assertion meskipun status tetap 401.
- **M/B** — Di `sr_token_row_test.go`, keempat fixture kini memakai `WHERE family_id = $1`. Untuk akun aktif, baris 29 dan 42 memeriksa `SESSION_ENDED` ketika baris hilang sebelum atau sesudah pengambilan lock. Baris 51 memeriksa kasus ketika hanya baris sesi yang hilang. Baris 128 memeriksa `UNAUTHORIZED` ketika kredensial BFF ditolak. Pembatasan penghapusan untuk M terlihat langsung pada SQL fixture.

Limitations: Penilaian statis ini mencakup slice 3. Kasus akun nonaktif atau hilang untuk B dan input pembulatan `.0004` serta `.0006` untuk E berada di luar kutipan. Tes tidak dijalankan sesuai permintaan.

### Slice 4

Verdict: REVISE  
Summary: [Certain] Dua disposisi masih memerlukan penguatan tes. Tes H memeriksa access token lama tanpa mencoba refresh, dan tes I memeriksa status serta kode galat tanpa memeriksa pesan generik.

Findings:

- id: F1  
  severity: medium  
  rule: H  
  path: apps/api/internal/modules/me/password_test.go:225  
  evidence: `ended || e.liveRows("famA") != 1` memeriksa alasan akhir sesi dan jumlah baris dengan `revoked_at IS NULL`. GET pada baris 228 memakai access token lama. Kedua assertion dapat lulus saat refresh keluarga tersebut gagal.  
  fix: Setelah respons `PASSWORD_INCORRECT`, kirim refresh token milik `famA` ke rute refresh. Periksa respons 200 dan gunakan access token hasil rotasi pada rute terproteksi.

- id: F2  
  severity: medium  
  rule: I  
  path: apps/api/internal/modules/me/sr_code_r1_test.go:29  
  evidence: `wantError(t, rec, 500, "InternalServerError", "INTERNAL_SERVER_ERROR")` juga dipakai pada baris 41. Helper `me` dan helper persetujuan di `settings` melewatkan field `message`. Ketiga tes tetap lulus jika hanya teks respons berubah.  
  fix: Pada ketiga respons, periksa `message == "Internal Server Error"`. Nilai tersebut berasal dari `apps/api/internal/platform/httpx/errors.go:117`.

Coverage:

- **C** — `me/sr_code_r1_test.go:17` memeriksa `wantError(t, rec, 401, "UnauthorizedError", "SESSION_ENDED")` untuk kedua kata sandi pada baris 10. Hasil lama `PASSWORD_INCORRECT` menggagalkan kasus kata sandi salah.
- **D** — Pasangan assertion sebelum dan sesudah stamp terdapat di `me/password_test.go:238,243`, `me/sessions_test.go:253,256`, dan `settings/change_test.go:129,132`. Setiap pasangan memeriksa GET 200 dengan token yang sama sebelum operasi menjawab 401 `UNAUTHORIZED`. Token yang sudah kedaluwarsa gagal pada GET pertama.
- **H** — `me/password_test.go:219` memakai `e.sessionToken("a1", "famA")`. Baris 224 memeriksa `PASSWORD_INCORRECT`, baris 225 memeriksa keadaan keluarga, dan baris 228 memeriksa GET 200. Bukti refresh masih kurang sesuai F1.
- **I** — `me/sr_code_r1_test.go:29,41` dan `settings/change_code_r1_test.go:17` mensyaratkan 500 `INTERNAL_SERVER_ERROR`. Ketiganya menolak respons lama 401 `PASSWORD_INCORRECT`. Baris 18 pada tes `settings` juga mensyaratkan status `pending`. F2 mencakup pesan respons.
- **R** — `rbac/stamp_test.go:74,88` memeriksa token yang sama pada rute terproteksi, dengan hasil 200 sebelum stamp dan 401 sesudahnya. Baris 85 memeriksa stamp `R + 1 ms`. Untuk token hasil login, baris 102 memeriksa `!iat.Equal(want)` dengan `want := r.Add(2 * time.Millisecond)`, lalu baris 105 mensyaratkan GET 200.
- **S** — `rbac/stamp_test.go:24` memakai `clock_timestamp() + interval '1 minute'` dan `RETURNING sessions_revoked_at`. Baris 25 membaca hasil melalui `Scan(&r)`. Assertion pada baris 85 dan 102 memakai nilai tersimpan tersebut.

Limitations: Tinjauan statis ini mencakup slice 4 pada `84eefff3`. Potongan `decision_time_test.go` hanya memuat header diff, sehingga assertion E tidak dapat dinilai di sini. Disposisi lain berada di luar potongan ini. Sesuai instruksi, tes tidak dijalankan.

### Slice 5

Verdict: REVISE  
Summary: [Certain] Tes K membuktikan stamp maju 1 ms pada setiap eksekusi, tetapi perubahan fixture menghilangkan cakupan untuk akun yang belum memiliki stamp. Dokumen Q juga keliru menyebut operasi yang gagal.

Findings:

- id: F1  
  severity: medium  
  rule: K  
  path: apps/api/migrations/auth_sessions_test.go:295  
  evidence: Baris 287 memastikan satu akun sasaran belum memiliki stamp yang memenuhi syarat. Baris 295 memberi akun itu stamp masa depan sebelum SQL rollback berjalan. Akibatnya, pemeriksaan baris 311 tetap lulus jika SQL melewatkan semua akun dengan stamp `NULL`.  
  fix: Pertahankan satu akun sasaran dengan stamp `NULL`. Gunakan akun sasaran kedua untuk memeriksa kenaikan stamp masa depan pada kedua eksekusi.

- id: F2  
  severity: low  
  rule: Q  
  path: docs/reviews/2026-12-26-session-persistence-retro-defects-be-security.md:141  
  evidence: Kalimat `A failed rollback gives the T1 request a 500` menyatakan bahwa rollback gagal. Disposisi Q menjelaskan kegagalan penulisan yang diikuti rollback transaksi.  
  fix: Gunakan `When a write fails, the transaction rolls back. T1 receives 500, and the family remains live.`

Coverage:

- **E — pembulatan.** `decision_time_test.go:25` memanggil `devicesession.TimeFromEpochMS(c.raw)`. Baris 19–20 memasangkan `base + 0.4` dengan `base` dan `base + 0.6` dengan `base + 1`. Assertion `got.UnixMilli() != c.want` pada baris 27 menangkap pemotongan pecahan `.6`. Baris 30 memeriksa presisi milidetik utuh.
- **K — SQL rollback.** `auth_sessions_test.go:278` memakai `GREATEST(sessions_revoked_at + interval '1 millisecond', clock_timestamp())`. Assertion `!got.Equal(want)` pada baris 305 memeriksa `R + 1 ms`, lalu `R + 2 ms`. Formula lama gagal pada eksekusi pertama. F1 mencakup regresi pada fixture.
- **Q — dokumentasi.** Baris 67 menyatakan `the T1 request gets 500 and the family stays live after the rollback`. Baris 141 memuat kekeliruan pada F2. Item ini tidak mengubah tes.
- **R — token dan rute.** `stamp_test.go:59` memasang `guard.Authenticate(ok)`. Baris 76 membuat token melalui `EncryptAccess`. Untuk SR-AC1, baris 120 memeriksa 200 sebelum stamp, baris 128 memeriksa `R + 1 ms`, dan baris 131 memeriksa 401 untuk token yang sama. Untuk SR-AC2, baris 108 membaca `iat` dari token hasil login. Baris 145 memeriksa `!iat.Equal(want)` dengan `want := e.r.Add(2 * time.Millisecond)`. Baris 148 memeriksa 200.
- **S — sumber R.** `stamp_test.go:47` menggunakan `clock_timestamp() + interval '1 minute'` dan `RETURNING sessions_revoked_at`. Assertion baris 128 dan 145 memakai nilai tersimpan tersebut. Asal jam terverifikasi dari SQL fixture.

Limitations: Pemeriksaan statis mencakup slice 5 pada `84eefff3`. Jumlah pembacaan jam dan urutannya terhadap lock pada item E berada di luar slice. Tes tidak dijalankan sesuai permintaan.

### Production mapping slice (A, B, C, I)

Verdict: APPROVED  
Summary: [Certain] Pada commit `84eefff3`, percabangan Go untuk A, B, C, dan I sesuai dengan tabel. Tidak ditemukan error yang terbuang, urutan cabang yang salah, dereferensi `nil`, atau kueri dalam loop pada baris yang ditinjau.

Findings: []

Coverage:

- **A — cocok.** Di `auth/service.go:351`, `now, err := s.decide(ctx, tx)` mengambil waktu keputusan. Baris 414 meneruskannya melalui `return s.endSession(ctx, q, cur, sess, devicesession.ReasonReuse, now)`. Baris 457 menyimpan `at: now`. Di baris 552, `recordEnd` memakai nilai itu langsung melalui `s.pusher.InsertAndPush(ctx, tx, st.at, []string{accountID},`.
- **B — cocok pada lapisan service.** Di `auth/service.go:310` dan `:359`, kedua cabang `pgx.ErrNoRows` memanggil `rowGone(ctx, s.pool, claims)` sebelum penguncian dan `rowGone(ctx, tx, claims)` sesudahnya. Di baris 283–285, `case err == nil && isActive(acc.Status):` mengembalikan `httpx.Unauthorized("Refresh token not recognized", "SESSION_ENDED")`. Di baris 286–287, `case err == nil, errors.Is(err, pgx.ErrNoRows):` mengembalikan `notRecognized()` untuk akun nonaktif atau hilang. Helper di baris 275 memanggil `httpx.Unauthorized("Refresh token not recognized", "")` dengan kode bawaan.
- **C — cocok pada lapisan service.** Di `me/sessions.go:225–238`, cabang `if !valid {` memanggil `GetCallerSessionReauth`. `case errors.Is(err, pgx.ErrNoRows):` mengembalikan `httpx.Unauthorized("Session ended", "SESSION_ENDED")`. Error baca lain diteruskan. Pembacaan yang berhasil menghasilkan `httpx.Unauthorized("Kata sandi salah", httpx.CodePasswordIncorrect)`. Untuk kata sandi benar, baris 240–249 memanggil `SetSessionReauth`. Cabang `if n == 0 {` mengembalikan `httpx.Unauthorized("Session ended", "SESSION_ENDED")`.
- **I — cocok pada ketiga lokasi.** Di `me/sessions.go:220–222` dan `me/profile.go:209–211`, `if verifyErr != nil {` mengembalikan `fmt.Errorf("me: verify password: %w", verifyErr)`. Di `settings/service_change_decide.go:340–342`, `if err != nil {` mengembalikan `fmt.Errorf("verify account password: %w", err)`. Ketiganya memeriksa error sebelum `if !valid {`. Untuk kata sandi salah, `me/profile.go:214` mengembalikan `httpx.Unauthorized("Current password is incorrect", httpx.CodePasswordIncorrect)`. `settings/service_change_decide.go:345` dan `me/sessions.go:238` memakai `httpx.Unauthorized("Kata sandi salah", httpx.CodePasswordIncorrect)`, dengan prioritas sesi berakhir sesuai C.

Limitations: Peninjauan terbatas pada empat file Go. Predikat SQL untuk `ended_at` serta pemetaan HTTP dari kode kosong ke `UNAUTHORIZED` dan error internal ke 500 berada di luar cakupan. Tes tidak dijalankan sesuai instruksi.

## Dispositions

| ID | Decision | Fix 3 |
|---|---|---|
| s3-F1 (O, medium) | Accepted | keep the T2 JTI from the rotation; after the rollback, the only live row of the family has that JTI |
| s4-F1 (H, medium) | Accepted | after `PASSWORD_INCORRECT`, refresh `famA` through the refresh route: 200, then the rotated access token answers 200 on a protected route |
| s4-F2 (I, medium) | Accepted | the three 500 tests also assert the message `Internal Server Error` (`httpx/errors.go:117`) |
| s5-F1 (K, medium) | Accepted | keep one target account with a NULL stamp; a second target account checks the future stamp on both passes |
| s3-F2 (E, low) | Accepted | the `pg_locks` query matches the two-part key of the account lock only |
| s2-F1 (F, low) | Accepted | remove the unused `prodRead` flag and its branch |
| s2-F2, s5? (L, low) | Accepted | fix the SR-AC5 fixture comment |
| s5-F2 (Q, low) | Accepted | "When a write fails, the transaction rolls back. T1 receives 500, and the family remains live." |

Candidate lesson: an auth CODE review prompt that asks the reviewer to "evaluate security controls" or "whether tests detect
weaknesses" made codex decline; a table of documented expected behavior per item got full verdicts.
