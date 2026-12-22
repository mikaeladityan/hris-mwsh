# Review: remove the ERP residue (CODE)

Plan: `docs/plans/2026-12-22-remove-erp-residue.md` · Branch: `feature/settings-erp-cleanup` → `staging`
Reviewer: codex:gpt-6-luna, effort medium (plan roster) · Transport: cli, `codex exec -s read-only`, detached checkout
Author: claude:claude-opus-5-5 · Base: `origin/staging`

| Round | Commit | Slices | Verdicts | Result |
|---|---|---|---|---|
| 1 | 45a50c6 | p production source (23 files), w1–w3 web tests (40), o api and scripts tests (19), d docs delta after the DESIGN review | p, w1, w3, o, d APPROVED; w2 REVISE (1 low) | w2-F1 rejected with evidence |
| 2 | 3af9d61 | delta 45a50c6..868f651, dispositions; 3af9d61 adds only the staging merge of PR #78 (docs) | APPROVED | – |

`git status --short` in the review checkout was empty after each round.

## Round 1 finding w2-F1

- id: F1
  severity: low
  rule: testing-policy
  path: apps/web/src/test/lib/print-host.test.ts
  evidence: Dalam skenario fallback tanpa `BroadcastChannel`, `preparedBy.position` berubah menjadi `"Staf HR"`, lalu ekspektasi membandingkan argumen pemanggilan persis dengan objek `preparedBy` yang sama. Jika implementasi meneruskan posisi lama `"PPIC"` atau mengubah posisi, tes tetap lolos karena `preparedBy` bukan nilai independen yang diharapkan.
  fix: Bandingkan argumen dengan objek literal ekspektasi terpisah yang menyatakan nilai HRIS yang diharapkan.


## Round 2 dispositions

- Slices p, w1, w3, o, d: APPROVED.
- w2-F1 (print-host.test.ts, `preparedBy` compared to itself): rejected. The assertion is unchanged
  by this branch: origin/staging has the same `toEqual([[load, preparedBy, render]])` with the
  "Planner"/"PPIC" object. The test checks that `printTableReportInHost` forwards `preparedBy`
  as is; only the fixture values changed.
- Author follow-up found while checking w2-F1 (commit 868f651): lowercase ERP slugs that the
  acceptance regex missed: test titles and ids `wo-single-approval`, `wo-*`, column id `wo`, role
  slug `ppic`, `INVENTORY` doc example, `po-*` names in L419 and the L102 keywords, and the
  flow example branch `bugfix/po-total-rounding`. Tests rerun: data-table-grid 19 pass,
  print-host and copy-role 25 pass; web gate and test:ui exit 0.
- After 868f651, commit 3af9d61 merges origin/staging fa50544 (PR #78, docs only). The merge
  had no conflict.

## Round 2 reply

Verdict: APPROVED
Summary: [Certain] Perubahan round 2 konsisten. Assertion yang ditolak pada round 1 tidak berubah, dan penggantian ID atau slug pada diff tetap cocok dengan referensinya.

Findings:
- None.

Coverage: `data-table-grid.test.tsx` (baris 50–175); `print-host.test.ts` (baris 258 dari diff); `copy-role.test.ts` (baris 30 dari diff); semua bagian delta pada `README.md`, `docs/ai-development-flow.md`, `L419`, dan `docs/lessons/README.md`.

Limitations: Tidak menjalankan tes sesuai instruksi. Belum membaca berkas `print-host.test.ts` dan `copy-role.test.ts` secara langsung; cuplikan delta menjadi dasar pemeriksaan untuk kedua perubahan itu.
## Candidate lessons

- The acceptance regex was case-sensitive for short ERP codes (`\b(QC|SKU|WO|PO)\b`), so lowercase
  slugs (`wo-*`, `ppic`, `po-*`) passed it. Fixed in 868f651 by a case-insensitive sweep. One-off
  for this cleanup; no new lesson.
