# Design review r1 — Fast verify after approval

- Reviewed commit: `004e993c` (branch `docs/fast-verify-after-approval`, base `staging` `1db3779c`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN (workflow docs), round 1
- Fix commits: `8e123692` (flow, template, branch-finish) and the commit that adds this file (plan)

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] Baris `verify` sesuai dengan flow §7 dan `POLICY.md` butir 3. Tiga kasus masih memerlukan aturan yang jelas: Fast tanpa reviewer, tugas yang selesai setelah persetujuan, dan commit ledger setelah verifikasi.

Findings:

- id: F1  
  severity: medium  
  rule: Flow §2.0, §2.1  
  path: docs/ai-development-flow.md:204  
  evidence: §2.1 meminta penulisan `## Record` sebelum putaran terakhir dan verifikasi penuh setelah persetujuan. Fast `docs` atau `chore` dengan reviewer `none` tidak menghasilkan putaran atau verdict tersebut.  
  fix: Untuk reviewer `none`, isi `## Record` setelah pemeriksaan tugas dan lanjutkan ke `branch-finish` §2. Terapkan kondisi yang sama pada templat.

- id: F2  
  severity: medium  
  rule: Flow §2.1, §7  
  path: docs/ai-development-flow.md:204  
  evidence: §2.1 meminta hasil `Verification` tugas sebelum putaran terakhir. Dalam plan ini, T2 baru menghasilkan `APPROVED` saat putaran berakhir. T3 bahkan bergantung pada T2.  
  fix: Batasi `## Record` pada hasil pemeriksaan implementasi, seperti T1. Commit hasilnya sebelum mengirim putaran pertama. Setelah `REVISE`, perbarui hasil yang terdampak sebelum putaran berikutnya. Catat hasil T2 dan T3 di ledger.

- id: F3  
  severity: medium  
  rule: `branch-finish` §2, §3, §4  
  path: docs/ai-development-flow.md:206  
  evidence: Jika §2 memeriksa SHA A, commit untuk menambahkan baris `verify` menghasilkan SHA B. §4 meminta verifikasi pada commit final. Pengecualian penggunaan ulang di §2 hanya menyebut keluaran O7, sedangkan plan mini ini berjalan inline.  
  fix: Cantumkan SHA yang diperiksa pada baris `verify`. Nyatakan bahwa hasil Fast tetap berlaku jika commit berikutnya hanya menambahkan baris bukti tersebut. Selaraskan §2 dan §4.

- id: F4  
  severity: medium  
  rule: Plan mini, Non-goals; `bug-fix` §8  
  path: .agents/skills/feature-plan/templates/plan-mini.md:44  
  evidence: Catatan bersama menetapkan tenggat sebelum putaran CODE untuk Bug, termasuk saat reviewer `none`. Instruksi baris `verify` juga tidak menyebut tier. `bug-fix` §8 menyediakan jalur tanpa reviewer, dan plan mengecualikan perubahan alur Bug.  
  fix: Buat dua butir berlabel `Bug` dan `Fast`. Rujuk langsung ke `bug-fix` §8 untuk Bug. Letakkan aturan baru tentang baris `verify` di bawah `Fast`.

- id: F5  
  severity: low  
  rule: Writing standard, Words 1  
  path: docs/plans/2026-12-26-fast-verify-after-approval.md:47  
  evidence: Plan menyebut hasil T1 “Verify output”. `branch-finish` §1 memakai “verify output” untuk hasil §2. Flow §2.1 membedakan kedua hasil karena tempat pencatatannya berbeda.  
  fix: Gunakan `task Verification output` untuk T1 dan `full verify output` untuk hasil `branch-finish` §2 secara konsisten.

Coverage: Plan mini T1–T3, flow §2.0, §2.1 dan §7, templat `## Record`, `branch-finish` §1–§4, `POLICY.md` butir 3, `bug-fix` §8, dan catatan `import-pipeline`. Pemeriksaan mencakup urutan langkah, sumber bukti, panjang kalimat, dan konsistensi istilah.  
Limitations: Review DESIGN ini menilai dokumen pada `004e993c`. Hasil perintah T1 berasal dari plan. Sesuai permintaan, saya tidak menjalankan ulang tes atau gate.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 | Accepted | Flow §2.1: reviewer `none` writes `## Record` after the task checks; no approval applies |
| F2 | Accepted | `## Record` holds the output of the implementation tasks; with a reviewer, committed before the first round and updated after a `REVISE`. Review and hand-off tasks record their result in the ledger |
| F3 | Accepted | The `verify` row names the checked SHA. `branch-finish` §2: a commit that only adds ledger rows after the verify keeps the result |
| F4 | Accepted | The template note has two items: Bug points to `bug-fix` §8; Fast points to flow §2.1 and holds the `verify` row rule |
| F5 | Accepted | "task Verification output" for the task result; "full verify output" for `branch-finish` §2, in the flow, the template, `branch-finish` §1, and the plan |

Candidate lessons: none new.
