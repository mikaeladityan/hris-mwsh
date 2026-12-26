# CODE review r7 — session persistence retro defects, whole branch (scope-limited)

- Reviewed commit: `fe268223` (delta `a6ff401e..64c81fd0`, QA fix 9)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: CODE, whole branch, round 7, scope-limited to the fix the user asked for at the QA sign-off (Q3, Q4)
- Result: APPROVED

## Reviewer reply (verbatim)

Verdict: APPROVED  
Summary: [Certain] Q3 memenuhi SR-BR3. Q4 membedakan waktu keputusan dari jam host pada sisi 401. Saya tidak menemukan cacat baru dalam cakupan QA fix 9.

Findings: []

Coverage:

- **Q3, transaksi.** `recordEnd` kini mengembalikan `fmt.Errorf("auth: the account of an ended session is gone: %w", err)` saat pembacaan akun menghasilkan `pgx.ErrNoRows`. Callback `db.InTx` mengembalikan `return s.recordEnd(ctx, tx, rec.AccountID, st)`, sehingga error membatalkan transaksi yang mengakhiri sesi. Aktivitas dan notifikasi `REUSE` memakai `tx` yang sama. [service.go:347](/Users/mandalika/orca/projects/hris-mwsh/apps/api/internal/modules/auth/service.go:347) · [db.go:53](/Users/mandalika/orca/projects/hris-mwsh/apps/api/internal/platform/db/db.go:53)
- **Q3, rute dan respons.** `ON DELETE CASCADE` menghapus token saat akun dihapus. Refresh membaca ulang token setelah memperoleh lock, sebelum memanggil `recordEnd`. Untuk error baru tersebut, `WriteError` mencatat penyebab di log dan mengirim HTTP 500 dengan kode `INTERNAL_SERVER_ERROR` serta pesan `Internal Server Error`. [Migrasi:222](/Users/mandalika/orca/projects/hris-mwsh/apps/api/migrations/00001_hris_init.sql:222) · [service.go:368](/Users/mandalika/orca/projects/hris-mwsh/apps/api/internal/modules/auth/service.go:368) · [errors.go:104](/Users/mandalika/orca/projects/hris-mwsh/apps/api/internal/platform/httpx/errors.go:104)
- **Q3, asersi regresi.** `if err == nil` memicu `t.Fatal("recordEnd returned nil for an account that is gone")` pada implementasi lama. Asersi `if n != 0` memeriksa bahwa transaksi berisi nol baris aktivitas. [sr_decision_test.go:461](/Users/mandalika/orca/projects/hris-mwsh/apps/api/internal/modules/auth/sr_decision_test.go:461)
- **Q4, asersi regresi.** Waktu keputusan melewati batas idle sebesar 1 ms. Jam host tertinggal 25 jam dan masih berada sebelum batas. `wantError(t, rec, 401, "UnauthorizedError", "SESSION_IDLE_EXPIRED", "")` gagal pada pemeriksaan status jika logika memakai jam host dan menghasilkan 200. Asersi kode juga membedakan kedaluwarsa idle dari penyebab 401 lain. [sr_decision_test.go:485](/Users/mandalika/orca/projects/hris-mwsh/apps/api/internal/modules/auth/sr_decision_test.go:485)

Limitations: Sesuai permintaan, saya tidak menjalankan tes. Tes langsung Q3 mengamati error dan jumlah aktivitas. Saya memverifikasi rollback produksi serta pemetaan HTTP 500 melalui pembacaan kode.

## Dispositions

No finding.
