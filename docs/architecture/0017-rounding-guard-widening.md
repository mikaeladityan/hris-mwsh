# 0017 Rounding guard widening

Status: Accepted (2026-11-26, T13; proposed 2026-11-26, branch `refactor/rounding-guard-widen`; plan
`docs/plans/2026-11-26-rounding-guard-widen.md`, follow-up of #435). Supersedes Decision 3 (Scope) of
[ADR 0016](0016-rounding-primitives-guard.md). The other decisions of ADR 0016 stay.

## Context

- ADR 0016 ran R013 on `src/modules/application/purchase/` as a pilot (PR #473, merged `597a5fa22`).
- R013 over all of `src/modules/application/` finds 40 new references (plan → Discovery → Codebase
  findings): 5 chunk counts, 12 job progress percents, 2 token times to live, 4 period indexes,
  14 approved planning formulas in `forecast/` and `prodev/`, and 3 D07 candidates (none changes a result today).
- Period arithmetic already lives in `packages/shared/src/lib/period-month.ts` (`addPeriodMonths`,
  `periodMonthRange`, `YYYY-MM` strings; 37 API files import it). No chunk helper exists.
- Without a generated Prisma client, `Prisma.Decimal` is `any`, and R013 reports every
  `Decimal#toFixed` (112 references in the probe).

## Decision

1. **Scope.** `R013_SCOPES` = `src/modules/application/`. A new `R013_EXCLUDED_SCOPES` in the rule
   file holds `{ folder, reason }` entries, relative to `src/modules/application/`: `forecast/` and
   `prodev/`, reason "approved planning formulas (ADR 0016 Decision 1)". An excluded folder that
   matches no production file is an error, as a stale `R013_EXEMPT` entry is.
2. **Chunk helper.** `chunk(items, size)` in `apps/api/src/lib/utils/chunk.ts` returns consecutive
   slices of at most `size` items, and no slice for an empty list. The five
   `Array.from({ length: Math.ceil(n / 1000) }, …)` expressions call it with the size 1,000.
3. **Year-month helpers.** `packages/shared/src/lib/period-month.ts` exports a `YearMonth` type
   (`{ year, month }`), `shiftYearMonth(period, months)`, and `yearMonthRange(from, to)` (inclusive,
   ascending, empty when `from` is after `to`). `addPeriodMonths` uses `shiftYearMonth`, so the index
   arithmetic exists once. The two issuance report loops and `resolveDefaultIssuanceRange` call
   them. `prodev/internal/prodev.period.utils.ts` stays unchanged (excluded folder; surgical change).
4. **Exemptions.** Each job progress percent and token time to live in scope gets an `R013_EXEMPT`
   entry with a reason ("job progress percent", "token time to live in whole seconds"). No entry
   names a money, price, rate, or quantity value.
5. **Stock opname count.** `warehouse/stock-opname/count/count.service.ts` writes
   `new Prisma.Decimal(row.counted_qty).toFixed(2)`, as `qc/issue/issue.service.ts:350` does. The
   stored value does not change: the request allows 2 decimals.
6. **Materials stock gap.** `forecast/recipe/materials/materials.service.ts` computes `stock_gap` as
   `new Prisma.Decimal(stock).sub(<requirement Decimal>).floor()`, then converts it to a number. The
   requirement stays the Decimal sum that `total_requirement` already converts. `forecast/` stays
   excluded from R013. Each BOM line floors (`src/lib/planning/recipe-bom.utils.ts:60`), so the
   requirement is whole and no result changes today; the Decimal floor keeps the gap exact if that
   line rule changes (correction 2026-11-26, L315).
7. **Setup check.** `makeR013` takes a `decimalResolves(project)` check. The default adds an
   in-memory probe file under `apps/api/` that imports `Prisma` from `@prisma/client`, reads the
   type of `Prisma.Decimal`, and removes the file. When the type is `any`, R013 reports one
   violation on the rule file ("Prisma.Decimal does not resolve: run bunx prisma generate") and skips
   the `toFixed` references whose receiver type is `any`. `Math.*` references and `number` receivers
   still count. Tests pass their own check.
8. **Docs.** D07 (`rules.md`, `rules/data.md`), `docs/conventions/check-conventions.md`, and ADR 0016
   (status line) name the new scope, the excluded folders, and the helpers.

## Alternatives

| Option | Why not |
|---|---|
| Money and quantity modules only (`purchase`, `inventory`, `qc`, `warehouse`, `suppliers`) | User choice Q1: a new module would start outside the guard |
| Exempt every non-business reference (about 23 entries) | User choice Q2: a large allowlist is reviewed less; the chunk pattern repeats 5 times (DRY) |
| A new `src/lib/period-index.ts` in the API | User choice D1: a second copy of the period arithmetic of `period-month.ts` |
| Include `src/lib/` in the scope | User choice Q5: `src/lib/` is business-agnostic (A08); business code there is a review finding |

## Consequences

- A new `Math.*` rounding or `Number#toFixed` in any application module outside `forecast/` and
  `prodev/` fails `bun run --cwd apps/api gate`, unless an exemption with a reason covers it.
- A new module is in the scope from its first file.
- Money or fractional quantity code in `forecast/`, `prodev/`, or `src/lib/` stays a review item
  (plan AB1, AB2).
- No response value changes (plan AC9 and AC10 are characterization cases).
