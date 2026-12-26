# CODE review r3 — session persistence retro defects, track be

- Reviewed commit: `5aead7bb` (delta `84eefff3..5aead7bb`: fix 3, tests and the evidence file only)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: CODE (per track), round 3; prompt worded as review against the documented behavior (see r2)
- Result: APPROVED on `5aead7bb`

## Reviewer reply (verbatim)

Verdict: APPROVED  
Summary: [Certain] Delapan perubahan pada `5aead7bb` sesuai dengan disposisi putaran kedua, termasuk opsi 2 untuk H. Pemeriksaan statis atas delta tidak menghasilkan temuan.

Findings:

- Tidak ada.

Coverage:

- **O** — `auth/sr_end_tx_test.go:88` menyimpan hasil rotasi melalui `t2 = e.rotateAtDecision(t1, attemptX, d, d)`. Baris 164 meneruskan `t2` ke pemeriksaan rollback. Asersi 127 mensyaratkan tepat satu baris aktif. Asersi 130 menambahkan `AND jti = $2` dengan `e.jtiOf(t2)`. Satu baris aktif dengan JTI lain akan gagal di baris 130.
- **H** — `me/password_test.go:224` memeriksa `"PASSWORD_INCORRECT"`. Baris 225 mensyaratkan satu baris aktif untuk `famA`. Asersi 229–230 memeriksa `revoked_at IS NULL` dan `jti = 'rt-famA' AND expires_at > (now() AT TIME ZONE 'UTC')`. Asersi 233 mensyaratkan tepat satu sesi dengan `ended_at IS NULL`. Ini memenuhi opsi 2 tanpa impor lintas modul. Dalam katalog aturan, larangan impor lintas modul tercantum pada A02.
- **I** — `me/sr_code_r1_test.go:31` dan `:52` memanggil `wantInternalMessage(t, rec)` setelah pemeriksaan 500. Asersi 37 memeriksa `if m := decode(t, rec)["message"]; m != "Internal Server Error"`. Pada `settings/change_code_r1_test.go:17`, `body := wantError(...)` mengambil respons persetujuan yang sama. Asersi 18 memeriksa `if body["message"] != "Internal Server Error"`. Ketiga tes akan gagal jika pesan hilang atau berbeda.
- **K** — `migrations/auth_sessions_test.go:299` menetapkan waktu mendatang hanya untuk `acc3` melalui `WHERE id = 'acc3' RETURNING sessions_revoked_at`. `acc` memulai putaran pertama dengan `NULL`. Asersi 320 menolak hasil `accStamp == nil || accStamp.Before(clockBefore)`. Asersi 325 mengharuskan nilai `acc` bertambah pada putaran kedua. Untuk `acc3`, asersi 313 memeriksa `r.Add(time.Duration(pass) * time.Millisecond)` pada kedua putaran.
- **E** — `auth/sr_decision_test.go:367` menambahkan `objsubid = 2 AND classid = 7302001 AND objid = hashtext('acc')::oid`. Predikat itu cocok dengan `pg_advisory_xact_lock(7302001, hashtext('acc'))` pada baris 358. Penantian pada kunci lain tidak memenuhi kondisi loop. Baris 370 menggagalkan tes saat batas waktu tercapai. Asersi 374 dan 385 memeriksa nol pembacaan jam selama kunci ditahan dan tepat satu setelah dilepas.
- **F** — `auth/main_test.go:180` kini memakai `decide := func(_ context.Context, _ devicesession.DBTX) (time.Time, error)`. Diff menghapus field `prodRead`, inisialisasinya, cabang `if prodRead.Load()`, dan argumen konstruktor pada baris 192. Disposisi ini berupa penghapusan kode uji sehingga tidak memerlukan asersi baru.
- **L** — `auth/sr_decision_test.go:142` dan `:150` menjelaskan “expires_at to \`base + 7 days\`”. Baris 151–152 mengisi `created_at` dan `last_seen_at` dengan `base`, serta `expires_at` dengan `base.Add(7*24*time.Hour)`. Baris 153–155 menjalankan refresh pada hari keenam dengan jam host 25 jam lebih maju. Asersi yang sudah ada pada baris 157 memeriksa `rec.Code != http.StatusOK`.
- **Q** — `docs/reviews/2026-12-26-session-persistence-retro-defects-be-security.md:141` memuat teks yang disepakati: “When a write fails, the transaction rolls back. T1 receives 500, and the family remains live.” Asersi pendukung berada di `auth/sr_end_tx_test.go:161` untuk status 500 dan `:164` untuk keadaan keluarga setelah rollback.

Limitations: Pemeriksaan bersifat statis pada delta `84eefff3..5aead7bb`. Sesuai permintaan, saya tidak menjalankan tes.

## Dispositions

No finding. The per-track CODE loop ends at this APPROVED.
