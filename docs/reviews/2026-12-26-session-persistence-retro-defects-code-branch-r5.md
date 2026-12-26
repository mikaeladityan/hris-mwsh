# CODE review r5 — session persistence retro defects, whole branch (scope-limited)

- Reviewed commit: `0466ff74` (delta `ea72af33..290aeba3`, QA fix 7)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: CODE, whole branch, round 5 (the review cap); one more scope-limited round on the fix diff closes the loop (review-loop step 7)
- Verdict: REVISE (one medium)

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: **[Certain]** SR-AC6 masih dapat lolos jika proses menulis `LOGOUT` kedua setelah commit. Kedua uji SR-BR1 menangkap regresi `stamp lama + 1 ms` melalui batas waktu inklusif yang sesuai dengan presisi kolom.

Findings:

- id: F1  
  severity: medium  
  rule: SR-AC6  
  path: apps/api/internal/modules/auth/sr_end_tx_test.go:125  
  evidence: Baris 107 hanya menghitung `LOGOUT` dengan deskripsi yang diharapkan. Jika `LOGOUT` kedua memakai deskripsi lain setelah commit, hitungan tetap satu. Kueri `xmin` mencocokkan kedua baris, tetapi `scanOne` hanya membaca satu. Uji lolos jika PostgreSQL mengembalikan baris pertama dari transaksi sesi.  
  fix: Hitung semua `LOGOUT` untuk akun tersebut dan wajibkan tepat satu. Pertahankan pemeriksaan deskripsi dan bandingkan `xmin` dari baris tunggal itu.

Coverage: SR-AC6 `if x != xmins["auth_sessions"] {` · SR-BR1 RBAC `if stamp.Before(before) || stamp.After(after) {` · SR-BR1 devicesession `if got := e.readStamp(); got.Before(before.UTC()) || got.After(after.UTC()) {`

Limitations: Tinjauan statis atas `ecc58ee8..0466ff74`. Sesuai instruksi, saya tidak menjalankan pengujian. Penilaian batas waktu mengikuti asumsi A3 bahwa jam PostgreSQL tidak bergerak mundur.

## Dispositions

| ID | Decision | Fix 8 |
|---|---|---|
| F1 (medium) | Accepted | SR-AC6 counts every `LOGOUT` entry of the account (exactly 1), keeps the description check, and compares the `xmin` of that single row |
