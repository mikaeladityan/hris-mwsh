# CODE review r3 — session persistence retro defects, whole branch

- Reviewed commit: `3fc6ce9e` (delta: fix 5, `7cb79aba`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: CODE, whole branch, round 3, with the SR-BR4 expected-behavior table
- Result: APPROVED on `3fc6ce9e`

## Reviewer reply (verbatim)

Verdict: APPROVED  
Summary: [Certain] Commit `3fc6ce9e` menutup F1. Seluruh respons pada tabel SR-BR4 sesuai kontrak, dan saya tidak menemukan regresi baru dalam delta sejak `84d5518f`.

Findings: Tidak ada.

Coverage:

- **Baris refresh hilang.** Sebelum lock, `service.go:322` memanggil `rowGone(ctx, s.pool, claims)`. Setelah lock, baris 371 memanggil `rowGone(ctx, tx, claims)`. Untuk akun aktif, baris 287 mengembalikan `httpx.Unauthorized("Refresh token not recognized", "SESSION_ENDED")`. Untuk akun nonaktif atau hilang, baris 289 mengembalikan `notRecognized()`. Baris 275 mempertahankan pesan yang sama, dan `httpx/errors.go:50` menetapkan kode bawaan `UNAUTHORIZED`. Keduanya berstatus 401.
- **Baris refresh masih ada, baris sesi hilang.** Di `service.go:383–390`, `if !active` menghasilkan `return refreshState{denied: notRecognized()}, nil`. Akun aktif mencapai `return refreshState{denied: endedError("")}, nil`, yang menghasilkan `httpx.Unauthorized("Session ended", "SESSION_ENDED")`. Baris 295–301 memetakan `pgx.ErrNoRows` ke `false, nil`, meneruskan galat baca lain, dan memeriksa `isActive(acc.Status)` untuk akun yang ditemukan.
- **Transaksi dan lock.** Di `service.go:336–342`, callback `db.InTx` menjalankan `store.New(tx).LockAccountSessions(ctx, rec.AccountID)` sebelum `s.decideRefresh(ctx, tx, claims, attemptID, dev)`. Pembacaan baru pada baris 383 memakai `accountIsActive(ctx, tx, claims.Sub)`. `devicesession.go:49` menjalankan kueri melalui `store.New(d).GetSessionAccount(ctx, accountID)`, sehingga pembacaan memakai transaksi yang memegang lock akun.
- **Assertion regresi.** `sr_token_row_test.go:60–63` menghapus baris sesi, menetapkan akun ke `SUSPENDED`, lalu memanggil `wantNoSessionCode(t, e, map[string]string{"refreshToken": rt}, "Refresh token not recognized")`. Baris 18 memeriksa 401, `UnauthorizedError`, kode `UNAUTHORIZED`, dan pesan tersebut. Pada `84d5518f`, `service.go:370` langsung mengembalikan `endedError("")`. Assertion akan gagal pada kode dan pesan meskipun statusnya sama-sama 401.

Limitations: Pemeriksaan bersifat statis sesuai permintaan. Saya tidak menjalankan tes. FK `refresh_tokens_account_id_fkey` memakai `ON DELETE CASCADE`, sehingga kasus akun hilang dengan baris refresh tetap ada hanya dapat diperiksa melalui alur kode.

## Dispositions

No finding. The whole-branch CODE loop ends at this APPROVED.
