# Review: remove the ERP residue (DESIGN, workflow docs)

Plan: `docs/plans/2026-12-22-remove-erp-residue.md` · Branch: `feature/settings-erp-cleanup`
Reviewer: codex:gpt-6-luna, effort medium (user choice) · Transport: cli, `codex exec -s read-only`, detached checkout
Author: claude:claude-opus-5-5 · Cap: 3 rounds

| Round | Commit | Slices | Verdicts | Result |
|---|---|---|---|---|
| 1 | 7bfcdfb | A agent docs and skills, B ADRs and lessons, C module docs, D code | A APPROVED, B REVISE, C REVISE, D APPROVED | B and C did not read their whole diff |
| 2 | 24d817b | the unread parts of B and C, in 6 parts of at most 10 files | 6 × REVISE | 5 accepted, 8 rejected with evidence |
| 3 | b2b3510 | delta and dispositions | APPROVED | – |

`git status --short` in the review checkout was empty after each round.

## Round 1 dispositions

- B-F1 (ADR 0012 refresh_tokens): partly accepted. The `refresh_tokens` table row existed before
  this change (b58a39b:docs/architecture/0012-data-retention.md:31) and the code implements it
  (apps/api/internal/platform/jobs/jobs.go:25 KindRefreshTokenCleanup; apps/api/cmd/worker/jobs_test.go:37
  RefreshTokenRetentionDays 30). The new context line "`refresh_tokens` had no fixed window" had no
  source; commit 24d817b removes it (delta: /tmp/erp-clean/review/delta-r2.diff).
- C-F1 (DESIGN.md **ERP** marker): rejected. docs/DESIGN.md:545 reads "A paragraph marked **HRIS**";
  the quoted text was the removed (minus) line of the diff.

## Round 2 dispositions

- B2-1 F1 (T09): rejected. T09 exists: .agents/skills/backend-dev-flow/references/rules.md:209.
- B2-1 F2 (FD04): rejected. FD04 exists: .agents/skills/frontend-dev-flow/references/rules.md:87.
- B2-1 F3 (list read sentence): rejected. It restates D09 (no N+1), which the section heading cites.
- B2-1 F4 (ADR numbers): rejected. 0031, 0032, 0033 exist in docs/architecture/.
- B2-2 F1 (erp-ci keyword): accepted, removed from L431.
- B2-3 F1 and C2-2 F2 (L057): rejected. L057 is a folded lesson: docs/lessons/README.md:87. Folded lessons have no entry file.
- C2-1 F1 (act-as warehouse scope): rejected. No act-as doc names a warehouse route now (rg "warehouse|transfer" docs/modules/act-as/ has no match); the quote was a removed line.
- C2-1 F2 (notification generic): rejected. The code is generic: apps/api/internal/platform/notify/notify.go:17 takes recipients from the caller; HRIS has no PO trigger.
- C2-1 F3 (transaction): accepted. notify.Insert takes the caller's store.DBTX; BR31 now says "in the transaction of the caller".
- C2-1 F4 (payload): accepted, "That payload" now names the clean job payload.
- C2-2 F1 (AC5 reason): accepted, reason added.
- C2-2 F3 (403 wording): accepted, UI and API behavior now separate. Route: apps/api/internal/modules/me/routes.go:66 uses ForbidActAs.
- C2-3 F1 (purchase order in PRD): rejected. rg "purchase" docs/prd/README.md has no match at this commit.

## Round 3 reply

Verdict: APPROVED
Summary: **[Certain]** Semua perubahan yang diterima sudah ada di delta. Penolakan yang saya periksa didukung bukti pada path yang dikutip; delta tidak menambah cacat yang terlihat.

Findings:
- Tidak ada.

Coverage: `/tmp/erp-clean/review/dispositions-r2.md`; `/tmp/erp-clean/review/delta-r3.diff`; `.agents/skills/backend-dev-flow/references/rules.md:209`; `.agents/skills/frontend-dev-flow/references/rules.md:87`; `docs/modules/notification/README.md`
Limitations: Saya tidak membuka seluruh path bukti yang disebut dalam dispositions, termasuk bukti ADR, lessons, implementasi notification, route, dan PRD.
## Candidate lessons

- A reviewer that quotes a `-` line of a diff reports removed text as a defect (round 1 C-F1,
  round 2 C2-1 F1, C2-3 F1). The round 2 prompt said so, and the round 2 rejections still came
  from it. Existing guard: the spec states that `-` lines are gone. No new lesson.
- A slice above about 600 diff lines was not read to the end at effort medium. Existing rule:
  `.agents/prompt-review.md` rule 8 (slices of at most 10 files). No new lesson.
