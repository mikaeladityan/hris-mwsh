# Design review r2 — policy ruleset record

- Reviewed commit: `183ed1b9` (delta `9b58902b..183ed1b9`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN (workflow docs), round 2
- Fix commit: `cb7d38fc`

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] F1, F2, F4, dan F5 sudah diperbaiki. F3 tetap terbuka karena pemeriksaan merge dapat menerima baris di luar ledger. Bukti putaran pertama juga belum tercatat di ledger.

Findings:

- id: F3  
  severity: medium  
  rule: Flow §7, Manual merge rule item 3  
  path: docs/reviews/2026-12-26-policy-ruleset-design-r1.md:60  
  evidence: Templat plan mini memang menempatkan `## Record` setelah `## Ledger`. Namun, flow §7 baris 533 dan `POLICY.md:85` mensyaratkan ledger sebagai bagian terakhir. Baris baru berawalan `|` di bawah `## Record` akan lolos kedua pemeriksaan `POLICY.md:86–89`.  
  fix: Pindahkan `## Record` sebelum `## Ledger` pada plan ini. Perbarui disposisi F3.

- id: F6  
  severity: medium  
  rule: Flow §7  
  path: docs/plans/2026-12-26-policy-ruleset.md:50  
  evidence: Delta menambahkan laporan putaran pertama dengan putusan `REVISE`, tetapi tabel ledger masih kosong. Flow §7 baris 534 mewajibkan satu baris per putaran.  
  fix: Tambahkan baris `review-DESIGN` untuk putaran pertama. Catat `9b58902b`, putusan `REVISE`, tiga temuan medium saat putusan, dan lokasi laporan.

Coverage: Delta `9b58902b..183ed1b9`, kelima disposisi, kewajiban `ci-ok`, pengecualian cleanup, istilah `non_fast_forward`, templat plan mini, dan aturan pemeriksaan ledger.

Limitations: Status publik dan branch default `staging` mengacu pada fakta API yang diberikan. Sesuai lingkup tinjauan, saya tidak menjalankan tes atau gate.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F3 | Accepted (r1 rejection withdrawn) | Flow §7 says "Keep the ledger at the end of the plan". The plan now has `## Record` before `## Ledger`. Follow-up: `feature-plan/templates/plan-mini.md` still puts `## Record` after `## Ledger`; that template change is its own agent-doc job |
| F6 | Accepted | Ledger rows for T1 and review r1 |

Candidate lessons: none new; the template conflict is a follow-up, not an incident on this branch.
