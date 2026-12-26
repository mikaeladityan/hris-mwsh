# Design review r2 — session persistence retro defects (refresh core)

- Reviewed commit: `e7f99d87` (delta `2ac806d6..e7f99d87`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN, round 2
- Fix commit: `076deee1`

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: **[Certain]** SR-BR1 belum menjamin pencabutan token ketika jam Postgres mundur. Tabel API juga melewatkan satu kode 401, dan dua kriteria penerimaan memerlukan prasyarat eksplisit.

Findings:

- id: F1  
  severity: high  
  rule: SR-BR1  
  path: docs/modules/auth/README.md:1071  
  evidence: Misalkan stamp lama 12:00:00.000 dan token terbit dengan `iat` 12:00:10.000. Jika jam mundur ke 12:00:09.000, formula menghasilkan stamp 12:00:09.000. Token dengan peran lama masih lolos pemeriksaan stamp setelah perubahan peran.  
  fix: Pastikan stamp pencabutan mencakup `iat` terbesar yang pernah diterbitkan untuk akun tersebut. Tambahkan kriteria untuk jam Postgres yang mundur.
- id: F2  
  severity: medium  
  rule: SR-BR5  
  path: docs/modules/auth/api.md:71  
  evidence: Ketiga operasi pemeriksaan kata sandi melewati `Authenticate`. Token act-as kedaluwarsa menghasilkan 401 `ACT_AS_ENDED` sebelum handler berjalan (`guard.go:217`). Tabel melewatkan kode tersebut.  
  fix: Cantumkan `ACT_AS_ENDED` sebagai hasil 401 dari `Authenticate` untuk ketiga operasi.
- id: F3  
  severity: low  
  rule: SR-BR1  
  path: docs/modules/auth/README.md:1082  
  evidence: SR-AC2 mengambil nilai S dari SR-AC1 tanpa menetapkan waktu login. Hasil tepat `S + 1 ms` mensyaratkan waktu login pada presisi tersimpan `≤ S + 1 ms`.  
  fix: Tetapkan bahwa login berlangsung saat jam Postgres masih di bawah R.
- id: F4  
  severity: low  
  rule: SR-BR2  
  path: docs/modules/auth/README.md:1085  
  evidence: SR-AC4a menyebut X saat percobaan ulang, tetapi tidak menetapkan X saat rotasi. Pada 60,000 detik, hasil 200 juga mensyaratkan T2 masih aktif dan belum dirotasi.  
  fix: Tetapkan X saat rotasi awal dan pertahankan T2 aktif serta belum dirotasi pada kedua pemeriksaan.

Coverage: Saya memeriksa seluruh 25 disposisi terhadap delta `2ac806d6..e7f99d87`. Dengan jam tetap di bawah R, kedua penulis menyimpan `R + 1 ms` dan login menghasilkan `R + 2 ms`. Selisih SR-AC3 adalah 59,500 dan 61,500 detik. Pembulatan SR-AC4a menghasilkan 60,000 dan 60,001 detik. Pada SR-AC5, umur sesi adalah 6 hari menurut Postgres dan 7 hari 1 jam menurut host. Jumlah aktivitas dan notifikasi pada SR-AC7 adalah 0/0 setelah rollback dan 1/1 setelah percobaan ulang berhasil. SR-AC7a menghasilkan satu aktivitas setelah transaksi berhasil. Saya juga memeriksa status HTTP, pemetaan alasan sesi, dan syarat antrean push.

Limitations: Pemeriksaan mencakup desain dan kode pada commit yang ditinjau. Sesuai instruksi, saya tidak menjalankan tes, gate, atau skenario QA.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 (high) | Accepted, by a user decision | User answer Q10: a backward step of the Postgres clock is an operations incident. SR-BR1 states its guarantee under ASSUMPTION A3 (the clock does not step backwards; D14 already relies on it). The plan adds the release checklist line. A column for the largest issued `iat` (a migration) was offered and not chosen |
| F2 | Accepted | `api.md`: the three password-entry operations also list 401 `ACT_AS_ENDED` from `Authenticate` (unchanged; `guard.go:98`) |
| F3 | Accepted | SR-AC2: the login runs while the Postgres clock is still below R |
| F4 | Accepted | SR-AC4a: T1 rotated to T2 by attempt X; T2 live and not rotated |

Candidate lessons: none new.
