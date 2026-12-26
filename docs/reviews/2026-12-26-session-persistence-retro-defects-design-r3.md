# Design review r3 — session persistence retro defects (refresh core)

- Reviewed commit: `7cfcc378` (delta `e7f99d87..7cfcc378`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN, round 3
- Fix commit: `23072df7`

## Reviewer reply (verbatim)

Verdict: APPROVED  
Summary: **[Certain]** F1–F4 tertutup. SR-BR1 membatasi jaminan pencabutan pada kondisi A3, dan Q10 menggolongkan mundurnya jam Postgres sebagai insiden operasional. Dua temuan baru bersifat redaksional.

Findings:

- id: F5  
  severity: low  
  rule: SR-BR5  
  path: docs/modules/auth/api.md:71  
  evidence: Ketiga baris hanya menyebut token kedaluwarsa. `guard.go:177–178` juga menghasilkan `ACT_AS_ENDED` ketika sesi hilang meskipun token masih berlaku.  
  fix: Nyatakan bahwa token kedaluwarsa merupakan salah satu contoh pada ketiga baris.
- id: F6  
  severity: low  
  rule: AGENTS.md, Writing standard  
  path: docs/modules/auth/README.md:1085  
  evidence: Kalimat pertama SR-AC4a melampaui batas 25 kata setelah penambahan prasyarat X dan T2.  
  fix: Pisahkan kondisi rotasi, status T2, waktu percobaan ulang, dan hasilnya menjadi kalimat pendek.

Coverage: Saya memeriksa delta `e7f99d87..7cfcc378` terhadap keempat disposisi. Ketiga operasi mencantumkan 401 `ACT_AS_ENDED`. SR-AC2 menetapkan login saat jam Postgres masih di bawah R. SR-AC4a menetapkan rotasi oleh X dan T2 yang masih aktif serta belum dirotasi. Setelah pembulatan, 60,000 detik menghasilkan 200 dan 60,001 detik menghasilkan 401.

Limitations: Tinjauan mencakup desain. Penerapan A3 pada daftar periksa rilis merupakan pekerjaan tahap berikutnya. Sesuai instruksi, saya tidak menjalankan tes atau gate.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F5 | Accepted | `api.md`: `ACT_AS_ENDED` when the act-as session ended, an expired act-as token being one example |
| F6 | Accepted | SR-AC4a split into short sentences |

Candidate lessons: none new.
