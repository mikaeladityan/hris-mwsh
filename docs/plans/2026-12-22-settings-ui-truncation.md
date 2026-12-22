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

## Record

QA report: n/a — presentation-only fix of one filter width; no endpoint, form, or flow change

Lessons: PENDING
