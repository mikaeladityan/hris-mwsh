# Design review r2 — bug report before approval

- Reviewed commit: `a83f4f53` (delta `99970271..a83f4f53`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN (workflow docs), round 2
- Fix commits: `dfaa851a` (skill) and the commit that adds this file (plan)

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] Urutan perbaikan, pemeriksaan, dan laporan sudah benar di `bug-fix`, tetapi rencana masih memuat dua urutan yang bertentangan. Instruksi pencatatan lesson dan penetapan status hotfix juga masih perlu diperbaiki.

Findings:

- id: F1
  severity: medium
  rule: bug-fix §8 langkah 2, L158
  path: docs/plans/2026-12-26-bug-report-before-approval.md:22
  evidence: Butir 4 menempatkan pembaruan laporan setelah commit perbaikan. Butir 1 pada baris 18 masih mewajibkannya dalam commit yang sama.
  fix: Selaraskan butir 1 dan 4. Commit perbaikan dahulu, jalankan pemeriksaan, lalu commit laporan dengan SHA dan hasil pemeriksaan.
- id: F2
  severity: medium
  rule: L032, bug-fix §8 langkah 2
  path: .agents/skills/bug-fix/SKILL.md:194
  evidence: Instruksi mencatat lesson dalam commit perbaikan muncul setelah commit laporan. Mengubah commit perbaikan saat itu mengganti SHA yang sudah tercatat dalam laporan.
  fix: Sertakan lesson yang berlaku saat membuat commit perbaikan. Perbarui `Lessons:` dalam commit laporan setelah pemeriksaan.
- id: F3
  severity: medium
  rule: branch-finish §2 dan §4
  path: .agents/skills/bug-fix/SKILL.md:178
  evidence: Pilihan `Ship` mengubah batas maksimum menjadi status tetap `Ready for PR`. Jika verifikasi wajib belum berjalan, `branch-finish` membatasi status pada `Implementation complete`.
  fix: Pulihkan `Ready for PR` sebagai batas maksimum. Tentukan status aktual dari bukti verifikasi.
- id: F7
  severity: low
  rule: bug-fix §8 langkah 2
  path: docs/plans/2026-12-26-bug-report-before-approval.md:32
  evidence: Tiga baris tetap cocok jika instruksi pengiriman HEAD dihapus atau dipindahkan sebelum commit laporan. T1 belum memeriksa SHA yang diterima reviewer.
  fix: Tambahkan pemeriksaan manual pada T1. Telusuri satu `REVISE` dan pastikan HEAD yang dikirim memuat laporan terbaru.

Coverage: [Certain] Saya memeriksa delta `99970271..a83f4f53` dan disposisi F1–F8. F4, F5, F6, dan pemisahan instruksi yang diminta F8 sudah terpenuhi. Close-out kini berjalan sekali. Untuk F3, ledger menampung keputusan `Ship`, dan keputusan `Continue` masuk laporan sebelum putaran berikutnya. Bukti mendukung pembatasan lingkup F3 terkait izin merge. Baris review memakai `this commit` sesuai aturan.

Limitations: Saya menilai dokumen secara baca-saja. Sesuai permintaan, saya tidak menjalankan tes atau gate. Hasil T1 berasal dari catatan pembuat.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 | Accepted | Plan Design item 1 says: commit the fix, run the checks, then commit the updated report |
| F2 | Accepted | §8 step 2: the lesson goes into the fix commit; the report commit holds the new SHA, output, and `Lessons:` line |
| F3 | Accepted | Ship: the readiness is at most "Ready for PR"; the verify evidence sets it (`branch-finish` §4) |
| F7 | Accepted | T1 Verification adds a manual trace of one `REVISE` round; the Record holds its result |

Candidate lessons: none new.
