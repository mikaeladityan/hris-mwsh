# Plan: settings-ui-truncation

Date: 2026-12-22 · Branch: `bugfix/settings-ui-truncation` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [settings](../modules/settings/README.md)

## Brief

- Goal: The sensitivity filter on the parameter list shows "Semua Sensit" instead of "Semua Sensitif".
- Expected result: The filter shows each option label in full at desktop width.
- Non-goals: Table column widths. A wide table scrolls inside its own container (`docs/DESIGN.md` DS-L05).

## Design

- Symptom: at a 1440 x 900 viewport, the filter trigger on `/system-settings/parameters` shows "Semua Sensit".
  Screenshot from the demo run on staging `f41b5bc` (kept outside the repo).
- Trigger: open the parameter list. The default value is "Semua Sensitif".
- Expected result: the full label. Source: the label text in `parameter-list.tsx:65`; a cut label hides its meaning.
- Root cause: `apps/web/src/features/settings/parameter/components/parameter-list.tsx:61` sets `sm:w-36` (144px).
  The padding, gap, and icon leave 94px for the value. "Semua Sensitif" needs 103px in Poppins 14px.
  Probe: the real app CSS in Chrome measured the value `scrollWidth` 103 against `clientWidth` 94.
- Fix: set `sm:w-44` (176px). This matches the Level filter of `version-table.tsx:61`.
- Siblings: the other Settings filters fit. Natural widths: "Tipe Karyawan" 153px in `w-44` and `w-48`, "Semua Status" 148px in `w-40`, "Semua Jenis" and "Nonaktif" in `sm:w-40`.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | ui | `apps/web/src/features/settings/parameter/components/parameter-list.tsx` | `frontend-ui` | probe before the fix: value `scrollWidth` 103 over `clientWidth` 94 (fails); after: `scrollWidth` equals `clientWidth` in the real app at 1440 x 900; `bun run --cwd apps/web test:ui -- src/test/settings`; `bun run --cwd apps/web typecheck` | – |

## Execution Context

- Plan approved: user, 2026-12-22 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: claude:sonnet (Orca worker)
- Code reviewer: codex:gpt-6-luna high
- Review cap: 5
- Finish: stop before push
- Team mode: solo
- Positions: SA=Mikael; ARC=Mikael; BE=n/a; FE=Mikael; QA=Mikael
- GitHub tracking: tidak

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| plan stop | – | claude:opus-5-5 | fb6729d → b4f453d | user approval (AskUserQuestion) | 0 | approved; executor sonnet; GitHub tracking tidak |
| T1 | T1 | claude:sonnet (Orca run_e0ba6c793162, ctx_0904fb12f854) | b4f453d → 2c6df21 | `test:ui -- src/test/settings`; `typecheck` | 0; 0 | 357 tests passed; transcript has no forbidden command |
| T1 check | T1 | claude:opus-5-5 | 2c6df21 | `typecheck` rerun; Chrome probe with the app CSS at 1440 x 900 | 0 | `sm:w-44` trigger 176px, value scrollWidth 103 = clientWidth 103 (before: 103 over 94) |
| security | T1 | claude:opus-5-5 | 2c6df21 → evidence commit | `check:security --base f41b5bc` | 0 | `security-quality: PASS (3 changed files, 1 security scope(s))`; `docs/reviews/2026-12-22-settings-ui-truncation-fe-security.md` |
| CODE r1 | T1 | codex:gpt-6-luna high | 0def09b | `codex exec -s read-only` (prompt-review CODE) | 0 | APPROVED, no finding; `docs/reviews/2026-12-22-settings-ui-truncation-code-branch-r1.md` |
| lessons | – | claude:opus-5-5 | – | `lessons.ts check` | 0 | L587 created; `lessons: ok` |
| self-review FE | T1 | claude:opus-5-5 | 085dbfe | `frontend-code-review` checklist on the diff | 0 | one class change; no F-rule or DS-rule hit; DS-L05 kept |
| final verify | – | claude:opus-5-5 | 085dbfe | `apps/web gate` (NODE_OPTIONS 8192); `test:ui`; `check:security`; `check-parity --strict`; `test:scripts`; `check:bun`; `check:workflow`; `check:plan-gate`; `check:golden`; `check-commit-msg`; `check-protected-branch` | 0 each | gate 0 error, logic 1123 passed; ui 720 passed; `security-quality: PASS (6 changed files, 1 security scope(s))`; parity 0 error; scripts 358 pass; workflow 0 error |
| self-review QA | – | claude:opus-5-5 | 085dbfe | `QA report: n/a` reason check | 0 | presentation-only class change; no endpoint, form, or flow; visual evidence is the Chrome probe |
| CODE r2 | T1 | codex:gpt-6-luna high | 52ec0c4 | `codex exec -s read-only` (delta 0def09b..52ec0c4) | 0 | REVISE, F1 low (r1 record line incomplete), accepted and fixed; `docs/reviews/2026-12-22-settings-ui-truncation-code-branch-r2.md`; merge rule item 3 needed a review of the post-approval lesson and Record edits, no lesson (one-step slip) |
| CODE r3 | T1 | codex:gpt-6-luna high | f997180 | `codex exec -s read-only` (delta 52ec0c4..f997180) | 0 | APPROVED, no finding; `docs/reviews/2026-12-22-settings-ui-truncation-code-branch-r3.md` |

## Record

Bug: the parameter list sensitivity filter shows "Semua Sensit" at 1440 x 900.
Root cause: the trigger width `sm:w-36` (144px) leaves 94px for the value; "Semua Sensitif" needs 103px in Poppins 14px — evidence: `parameter-list.tsx:61`, Chrome probe with the app CSS (value scrollWidth 103, clientWidth 94).
Fix: `sm:w-36` → `sm:w-44` (2c6df21).
Test: Chrome probe — before 103 over 94 (cut), after 103 = 103 in a 176px trigger. Presentation-only, so no new component test (testing policy).
Verification: `test:ui -- src/test/settings` exit 0 (357 passed); `typecheck` exit 0 (worker and orchestrator rerun); `check:security` PASS. Final verify on 085dbfe: see the ledger row `final verify`.
Security: none — checked: permission layers, session, CSRF, server functions, XSS, env, dependencies (class change only).
Review: `docs/reviews/2026-12-22-settings-ui-truncation-code-branch-r1.md` — APPROVED (codex:gpt-6-luna high, round 1, 0def09b)
Related risks: none; the other Settings filters fit (measured in the plan ## Design).

QA report: n/a — presentation-only fix of one filter width; no endpoint, form, or flow change

Lessons: L587
