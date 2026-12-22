# QA report — remove-erp-residue

- Branch: `feature/settings-erp-cleanup`
- Plan: `docs/plans/2026-12-22-remove-erp-residue.md`
- Module docs: the plan → Design (a repo-wide cleanup; no module behavior changes)
- Tested code commit: `3af9d61`
- QA holder: Mikael · Mode: solo
- Result: PASS

The user asked for QA because visible text changed. Two visible texts change:

1. The hint of the **Cari menu** dialog (`apps/web/src/components/layout/menu-search.tsx:91`):
   "Ketik nama menu, misalnya stok atau pembelian." → "Ketik nama menu, misalnya pengguna atau jabatan."
2. The print signature placeholders: "( PPIC )" → "( Staf HR )" and "( Direktur / CSCO )" → "( Direktur )".
   No HRIS screen calls the print components yet (`docs/modules/table-reports.md`: pattern only),
   so this text shows on no screen today.

## Black box

| ID | AC | Steps | Expected | Actual | Result | Evidence |
|---|---|---|---|---|---|---|
| BB1 | – (menu search hint) | Sign in. Select **Cari menu**, or press Ctrl+K or Cmd+K. Read the text under the title | "Ketik nama menu, misalnya pengguna atau jabatan." | As expected | PASS | User check in the browser, 2026-12-22 ("BB lulus") |
| BB2 | – (menu search) | In the same dialog, type "jabatan" | The Jabatan menu shows; selecting it opens the page | As expected | PASS | User check in the browser, 2026-12-22 ("BB lulus") |

## White box

| ID | BR or X | Code location (path:line) | Test that proves it | Result | Note |
|---|---|---|---|---|---|
| WB1 | Print signature labels | `apps/web/src/lib/utils/print-report.ts:252`, `:263` | `apps/web/src/test/lib/print-report.test.ts` → "includes 3-column signature area with Staf HR, Head Dept/Manager, and Direktur" | PASS | Asserts "( Staf HR )" and "( Direktur )" |
| WB2 | Print signature labels (component) | `apps/web/src/components/ui/print-report.tsx:103`, `:121` | `apps/web/src/test/components/ui/print-report.test.tsx` → "renders header, auto-generated stamp, and table with canonical classes" | PASS | Asserts both labels by text |
| WB3 | Permission grouping | `apps/web/src/features/rbac/permission/use.permission.ts:14` | `apps/web/src/test/rbac/permissions-grouping.test.ts` → "falls back to the existing module presentation label" | PASS | Label is `group ?? module`; the HRIS catalog has no `inventory` module |
| WB4 | No reader of removed items | `apps/web/src/styles.css`, `apps/web/src/types/env.d.ts`, `apps/web/src/lib/clean-trash-message.ts` (deleted) | `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web gate` (typecheck, 1116 tests) and `bun run --cwd apps/web build` | PASS | `rg` finds no reader of `--highlight`, `VITE_PO_PRINT_*`, or `clean-trash-message` |
| WB5 | API behavior unchanged | `apps/api/internal/platform/auth/user.go:25`, `apps/api/internal/platform/rbac/rbac.go:2` (comments only) | `bun run --cwd apps/api test` (30 packages ok) | PASS | Test fixtures only change names |

## Security evidence

| File | Status line | High or medium closed? |
|---|---|---|
| `docs/reviews/2026-12-22-remove-erp-residue-security.md` | Status: PASS | No finding |

## Code review

| Record | Target | Verdict | Open items |
|---|---|---|---|
| `docs/reviews/2026-12-22-remove-erp-residue-design.md` | docs, skills, agent docs (b2b3510) | APPROVED (round 3) | none |
| `docs/reviews/2026-12-22-remove-erp-residue-code.md` | code and tests (3af9d61) | APPROVED (round 2) | none |

## Findings

| ID | Severity | Finding | Status |
|---|---|---|---|
| – | – | none | – |

## Sign-off

- QA: Mikael (white box by claude:claude-opus-5-5), 2026-12-22
- Black box (solo mode: the user): Mikael, 2026-12-22
