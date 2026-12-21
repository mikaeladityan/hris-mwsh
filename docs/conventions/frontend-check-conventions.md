# Frontend check-conventions (semantic linter)

> Design-time counterpart: the rule catalog in `.agents/skills/frontend-dev-flow/references/rules.md` (checker codes map to rule IDs there).

ts-morph linter for FE SOP rules that inspect function bodies. Run:

    cd apps/web && bun scripts/check-conventions.ts
    cd apps/web && bun scripts/check-conventions.ts --rule F001

Exit code 1 if any `error`-severity violation; `warn` never fails. The rules live in
`apps/web/scripts/conventions/` and are registered in `index.ts`.

| ID | Severity | Rule |
|----|----------|------|
| F001 | error | No explicit `any` in `src/features/`, `src/components/`, `src/lib/`, `src/hooks/` — also bans `as any`, `Record<string, any>`, bare `Function` |
| F002 | error | Hooks calling `useMutation` must be named `useForm*`/`useAction*` |
| F003 | warn | Component files ≤ 400 lines |
| F004 | error | `useMutation` call has explicit type generic |
| F005 | error / warn | No local copy of a wire schema: a `Response*` or `Param*` name in a feature schema file is an error; any other direct `z.` schema export is a warning. Wire types come from `@hris/contract` through `src/lib/contract-types.ts` (ADR 0032 §5) |
| F006 | warn | Exported function return type uses `unknown` — use specific DTO/interface instead |
| F007 | error | No `z.coerce.*` in production source |
| F008 | error | A table column with a renderer `header` (arrow function, function expression, or helper call) sets `meta.label`; a spread object that replaces `header` counts as a column; an empty string `header` needs the label too; group columns and the `select` column are exempt |
| FA01 | error | A route file holds `Route`, one page component, and optional pending and error components |
| FA02 | error | A server function (`<name>Fn`, `createServerFn` of a feature) is called only in `*.service.ts` files (ADR 0033 §1) |
| FA05 | error | A relative import is `./x` or `../x` only; deeper paths use `@/` |
| FA06 | error | `queryKey` and `queryFn` live in `*.queries.ts` factories; cache calls use factory roots |
| FD04 | error | `validateSearch` does not call `<Schema>.parse(search)`; use the lenient helper of `@/lib/list-search` |
| FS1 | error | No cross-feature `.service.ts` import (`.queries.ts`/hooks/types are fine) |

Several rules (F002, FA01, FA02, FA05, FA06, FD04) keep a baseline file `*-baseline.ts`. Never
add an entry: fix the new violation instead. Read the header of each baseline file.

## Exceptions

None yet — add here if a rule needs a documented, reasoned exemption. Each entry must carry a
one-line reason in the code.

## Gates (wired)

Same mechanism as the API (`check-conventions.md` → Gates). The repo installs no Git hooks.
`apps/web`'s `gate` script runs in `frontend-verify` before a push and in
`.github/workflows/sop-gate.yml` through `bunx turbo run gate`; the `frontend-ui` CI job runs
`test:ui`.

Run the same gate locally in one shot:
```bash
cd apps/web && bun run gate   # check:conventions && check:arch && typecheck && vitest run
```
