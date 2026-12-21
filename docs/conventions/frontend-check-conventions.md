# Frontend check-conventions (semantic linter)

> Design-time counterpart: the rule catalog in `.agents/skills/frontend-dev-flow/references/rules.md` (checker codes map to rule IDs there).

ts-morph linter for FE SOP rules that inspect function bodies. Run:

    cd apps/web && bun scripts/check-conventions.ts
    cd apps/web && bun scripts/check-conventions.ts --rule F001

Exit code 1 if any `error`-severity violation; `warn` never fails.

| ID | Severity | Rule |
|----|----------|------|
| F001 | error | No explicit `any` in `src/features/`, `src/components/`, `src/lib/`, `src/hooks/` — also bans `as any`, `Record<string, any>`, bare `Function` |
| F002 | error | Hooks calling `useMutation` must be named `useForm*`/`useAction*` |
| F003 | warn | Component files ≤ 400 lines |
| F004 | error | `useMutation` call has explicit type generic |
| F005 | warn | No local schema mirror (import from `@hris/shared`) — tracks SP4 migration |
| F006 | warn  | Exported function return type uses `unknown` — use specific DTO/interface instead |
| F007 | error | No `z.coerce.*` in production source |
| F008 | error | A table column with a renderer `header` (arrow function, function expression, or helper call) sets `meta.label`; a spread object that replaces `header` counts as a column; an empty string `header` needs the label too; group columns and the `select` column are exempt |
| FS1 | error | No cross-feature `.service.ts` import (`.queries.ts`/hooks/types are fine) |

## Exceptions

None yet — add here (mirroring `apps/api`'s `R002_EXEMPT` pattern) if a rule needs a documented, reasoned exemption. Each entry must carry a one-line reason in the code, same as the backend convention.

## Gates (wired)

Same mechanism as backend (`check-conventions.md` → Gates). The repo installs no Git hooks.
`apps/web`'s `gate` script runs in `frontend-verify` before a push and in
`.github/workflows/sop-gate.yml` through `bunx turbo run gate`; the `frontend-ui` CI job runs
`test:ui`.

Run the same gate locally in one shot:
```bash
cd apps/web && bun run gate   # check:conventions && check:arch && typecheck && vitest run
```
