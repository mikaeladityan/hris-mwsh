# CODE review r2 — session persistence retro defects, whole branch

- Reviewed commit: `52ac7362` (delta: fix 4, `884feac2` and `6b58dd62`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: CODE, whole branch, round 2
- Verdict: REVISE (one medium); every round 1 item met; the s4-F1 rejection is supported

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] Pada `52ac7362`, kontrak refresh masih mencampur dua kasus yang menghasilkan kode 401 berbeda. Perubahan tes memenuhi disposisinya, termasuk asersi SR-AC4 yang akan gagal jika implementasi memakai jam host.

Findings:

- id: F1  
  severity: medium  
  rule: s1-F1 / s3-F1 / SR-BR4  
  path: `packages/contract/openapi/paths/auth.yaml:118`  
  evidence: Frasa “refresh row or session no longer exists” menerapkan syarat akun aktif pada kedua kasus. `service.go:283` memeriksa status akun saat baris refresh hilang. Jika baris refresh masih ada tetapi sesi hilang, `service.go:370` langsung memanggil `endedError("")`. Fungsi itu mengembalikan `SESSION_ENDED` pada baris 242, termasuk untuk akun nonaktif. `components/responses.yaml:8` mengulang klaim yang sama.  
  fix: Dokumentasikan kedua kasus secara terpisah pada operasi refresh dan respons bersama. Batasi syarat akun aktif pada kasus baris refresh hilang. Regenerasi kontrak.

Coverage:

- **s1-F1 / s3-F1 — sebagian.** `auth.yaml:117` memuat “when the API can tell why the session ended”. `responses.yaml:8` memuat “only for an active account”. Teks baru juga ada di bundle, TypeScript, dan spesifikasi tertanam Go. Cakupan syarat akun aktif masih salah seperti dijelaskan pada F1.
- **s4-F2 / s2-F1 — terpenuhi.** `sr_decision_test.go:106` menetapkan `host := d.Add(57 * time.Second)`. Sejak rotasi, jam host maju 59 detik, sedangkan waktu keputusan maju 60,001 detik. Respons 200 dari perilaku lama akan gagal pada baris 110, `wantError(t, rec, 401, "UnauthorizedError", "SESSION_REUSE", "")`. Baris 111 juga memeriksa alasan akhir sesi.
- **s4-F3 — terpenuhi.** `sr_decision_test.go:369` memanggil `cancelReq()` setelah rollback. Baris 371 menunggu dengan `<-done` jika hasil belum diterima. Jalur sukses menerima hasil pada baris 399. Asersi pada baris 392 dan 404 meminta nol pembacaan jam selama lock ditahan dan tepat satu setelah dilepas.
- **s7-F1 — terpenuhi.** `auth_sessions_test.go:302` membaca `SELECT clock_timestamp()::timestamptz(3)`. Asersi baris 320, `accStamp == nil || accStamp.Before(clockBefore)`, kini membandingkan batas bawah pada presisi kolom. Batas lama dapat menggagalkan tes ketika kedua waktu dibulatkan ke milidetik yang sama.
- **s4-F1 — penolakan didukung.** `devicesession.go:72` memanggil `return TimeFromEpochMS(ms), nil`. `decision_time_test.go:20` mengharapkan `base + 1` untuk `base + 0.6`. Pemotongan pecahan akan gagal pada baris 27, `if got.UnixMilli() != c.want`.
- **s4-F4 — terpenuhi.** `sr_decision_test.go:366` memeriksa `err != nil && !errors.Is(err, pgx.ErrTxClosed)`. Baris 367 melaporkan setiap galat rollback lain melalui `t.Errorf("rollback of the lock transaction: %v", err)`.
- **s2-F2 / s5-F1 — terpenuhi.** `sr_end_tx_test.go:98` menyatakan “the counts and the link. SR-AC7 is the atomicity check”. Baris 107, 110, dan 117 memeriksa jumlah. Baris 114 memeriksa tautan melalui `e.fanoutNaming(id)`. Untuk setiap insert yang digagalkan, SR-AC7 memanggil `wantReuseEndWritesNothing(t, e, fam, t2)` pada baris 165.
- **s3-F2 — terpenuhi.** Delta menghapus deklarasi `func RegisterWithVerifier(` dari `export_test.go`. Pencarian di `apps/api` tidak menemukan referensi tersisa.
- **s6-F1 — terpenuhi.** `sr_code_r1_test.go:12` mempertahankan kasus `"right password": password` bersama kasus kata sandi salah. Keduanya menghapus baris sesi dan menjalankan `wantError(t, rec, 401, "UnauthorizedError", "SESSION_ENDED")` pada baris 19. Tes duplikat di `sessions_test.go` telah dihapus.

Limitations: Pemeriksaan bersifat statis. Sesuai permintaan, tes tidak dijalankan.

## Dispositions

| ID | Decision | Fix 5 |
|---|---|---|
| F1 (medium) | Accepted, fixed in the code | SR-BR4 says a missing or inactive account answers 401 with no session code. Today a live refresh row with a gone session row answers `SESSION_ENDED` for any account (`service.go:370` → `endedError("")`). The session-gone branch takes the same account-status rule as `rowGone`: active → `SESSION_ENDED`, inactive or missing → `UNAUTHORIZED`. The contract text of fix 4 then holds for both cases. Tests: session gone with an active, an inactive, and a missing account |

Candidate lessons: none new.
