# Plan review r2 — session persistence retro defects (refresh core)

- Reviewed commit: `15160b3b` (delta `04f72a30..15160b3b`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: PLAN, round 2
- Fix commit: `d49f10c6`

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] T8 menetapkan waktu kedaluwarsa yang keliru. T9 belum menentukan cara memicu kegagalan River, dan T10 mewajibkan satu pengujian gagal meski perilakunya sudah benar.

Findings:

- id: F1
  severity: high
  rule: SR-BR2
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:43
  evidence: T8 mensyaratkan `expires_at` sama dengan waktu keputusan. `service.go:450` menghitung `min(waktu keputusan + batas idle, batas absolut)`. Kesamaan tersebut membuat token pengganti langsung kedaluwarsa.
  fix: Gunakan nilai persis untuk setiap asersi. Periksa `revoked_at`, `last_seen_at`, dan `created_at` terhadap waktu keputusan. Hitung `expires_at` dengan rumus rotasi dan kedua `iat` dengan rumus N2.

- id: F3
  severity: medium
  rule: SR-AC7
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:73
  evidence: `push.go:90` mendeklarasikan `Jobs` sebagai `*river.Client[pgx.Tx]`. N3 mengandalkan kegagalan `InsertManyTx`, tetapi belum menentukan pemicunya. Mengosongkan `Jobs` menghasilkan sukses pada `push.go:107`.
  fix: Gunakan klien River asli dengan push aktif. Pasang trigger pada tabel job di basis data uji untuk menggagalkan insert fan-out. Lepaskan trigger sebelum mencoba ulang.

- id: F8
  severity: medium
  rule: SR-AC8
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:45
  evidence: T10 mewajibkan RED untuk ketiga kasus `SESSION_ENDED`. Saat baris sesi hilang tetapi baris token masih ada, `service.go:328` sudah memanggil `endedError("")`. Fungsi itu mengembalikan `SESSION_ENDED` pada baris 236.
  fix: Jadikan kasus baris sesi hilang sebagai pengujian yang harus tetap hijau. Wajibkan RED untuk dua kasus hilangnya baris token.

- id: F9
  severity: low
  rule: N0
  path: docs/plans/2026-12-26-session-persistence-retro-defects.md:46
  evidence: Perintah kedua `go test` pada T11 tidak memakai `-v`. Saat paket lulus, laporan tidak memuat baris `--- PASS` per pengujian yang diminta N0.
  fix: Tambahkan `-v` pada perintah pengujian paket `me` dan `settings`.

Coverage: Saya memeriksa disposisi F1–F12, direktori kerja perintah, dan pola `-run` terhadap nama yang direncanakan. Seluruh 19 baris tugas memiliki sembilan kolom tanpa `|` tambahan. F2, F4–F7, dan F10–F12 tertutup. Judul pengujian BFF cocok dengan `session-notice.test.ts:36`.

Limitations: Pemeriksaan bersifat statis sesuai permintaan. Saya tidak menjalankan tes atau gate. Eksekusi regex terhadap pengujian Go baru menunggu implementasi.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 (high) | Accepted | T8: `revoked_at`, `last_seen_at`, `created_at` equal the decision time; `expires_at` = min(decision time + idle, absolute end); both `iat` = max(decision time, stamp + 1 ms) |
| F3 | Accepted | N3: a trigger on the River job table of the cloned test database fails the fan-out insert (real client, push on); dropped before the retry |
| F8 | Accepted | T10: RED for the two token-row cases; the ended-session case is a green guard (`service.go:328`) |
| F9 | Accepted | T11: `-v` on the package run |

Candidate lessons: none new.
