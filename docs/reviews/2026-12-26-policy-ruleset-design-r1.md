# Design review r1 — policy ruleset record

- Reviewed commit: `9b58902b` (branch `docs/policy-ruleset`, base `staging` `dd7173b6`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN (workflow docs), round 1
- Fix commit: `2794bce2`

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] Identitas ruleset, kedua ref, kedua aturan, dan daftar bypass cocok dengan bukti API. Dua instruksi operasional masih bertentangan, yaitu kapan mengaktifkan `ci-ok` dan kapan menawarkan penghapusan branch.

Findings:

- id: F1  
  severity: medium  
  rule: Workflow docs self-check, item 2  
  path: docs/testing/ci.md:104  
  evidence: Panduan CI memerintahkan aktivasi `ci-ok` saat repositori beralih ke Pro atau menjadi publik. `POLICY.md:110–111` mensyaratkan keputusan pengguna. Perubahan paket saja dapat memicu dua tindakan berbeda.  
  fix: Ubah panduan CI agar merujuk keputusan pengguna di `POLICY.md`. Pertahankan kewajiban memeriksa `ci-ok` sebelum merge.

- id: F2  
  severity: medium  
  rule: Workflow docs self-check, item 2  
  path: POLICY.md:49  
  evidence: Baris 49 menyatakan GitHub menghapus head setiap PR setelah merge. Baris 52 menyatakan `staging` tetap ada. `branch-finish` §6 juga masih menawarkan opsi hapus untuk PR dengan tracking sebelum mengecualikan `main` dan `staging` pada langkah pascamerge.  
  fix: Batasi penghapusan otomatis pada head yang boleh dihapus. Lewati pertanyaan cleanup untuk `staging` pada release PR dan `main` pada back-merge PR. Selaraskan `branch-finish` §6 dan `github-tracking` bagian “Branch cleanup”.

- id: F3  
  severity: medium  
  rule: Flow §7, Manual merge rule item 3  
  path: docs/plans/2026-12-26-policy-ruleset.md:43  
  evidence: `## Record` muncul setelah `## Ledger` pada baris 51. Flow §7 menempatkan ledger di akhir plan. `POLICY.md:84–88` mengandalkan urutan itu saat memeriksa perubahan setelah persetujuan.  
  fix: Pindahkan `## Record` sebelum `## Ledger`. Dengan urutan itu, pemeriksaan teks sebelum ledger juga mencakup Record.

- id: F4  
  severity: low  
  rule: Writing standard, aturan 1  
  path: POLICY.md:45  
  evidence: “GitHub does not block … a direct push” mencakup direct push yang menulis ulang riwayat. Aturan `non_fast_forward` memblokir pembaruan tersebut.  
  fix: Gunakan “direct fast-forward push” untuk operasi yang masih diizinkan. Gunakan “non-fast-forward update” untuk operasi yang diblokir di kebijakan dan flow §2.0.1.

- id: F5  
  severity: low  
  rule: Writing standard, aturan 1 dan 9  
  path: docs/plans/2026-12-26-policy-ruleset.md:19  
  evidence: “deletion and force push are now blocked” menggunakan bentuk pasif meskipun pelakunya diketahui. “`ci-ok` and up to date stay open” juga tidak menjelaskan apakah pemeriksaannya berjalan atau wajib.  
  fix: Gunakan “The ruleset blocks deletion and non-fast-forward updates. GitHub requires neither `ci-ok` nor an up-to-date branch.”

Coverage: Diff `dd7173b6..9b58902b`, plan mini, fakta API yang diberikan, `AGENTS.md`, kebijakan merge, flow, panduan CI, serta kedua panduan cleanup. Rujukan “Repository settings”, “Workflow docs self-check”, flow §2.0.1, dan `branch-finish` §6 tersedia.

Limitations: Bukti API berasal dari pemeriksaan penulis. Daftar hasil yang diberikan tidak memuat nilai `default_branch`. Tinjauan ini hanya membaca dokumen, tanpa menjalankan tes atau gate.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 | Accepted | `docs/testing/ci.md`: `ci-ok` becomes a required check only on the user's decision; the "private repository" claim is gone (the repository is public) |
| F2 | Accepted | `POLICY.md` excepts `main` and `staging` from the automatic deletion. `branch-finish` §6 and `github-tracking` → Branch cleanup never ask the cleanup question for a head `main` or `staging` |
| F3 | Rejected | `.agents/skills/feature-plan/templates/plan-mini.md` puts `## Record` after `## Ledger` (lines 42 and 50); this plan mini follows the template. The rule "Ledger last" (L314) is for the full plan. Moving `## Record` in the template is a separate agent-doc change. Here, `## Record` did not change after the approval |
| F4 | Accepted | `POLICY.md` and flow §2.0.1 item 8 say "non-fast-forward update"; the allowed case is "a direct fast-forward push" |
| F5 | Accepted | Plan Design item 2 is active and names what GitHub does not require |

Candidate lessons: none new.
