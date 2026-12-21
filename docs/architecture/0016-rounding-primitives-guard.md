# 0016 Rounding primitives guard

Status: Accepted (2026-11-26; Decision 3 superseded by [ADR 0017](0017-rounding-guard-widening.md); proposed 2026-11-25, branch `refactor/rounding-primitives-guard`; plan
`docs/plans/2026-11-25-rounding-primitives-guard.md`, issue #435).

## Context

Rule D07 forbids float arithmetic on money, rates, and fractional quantities. Its gate is `review`
only (`.agents/skills/backend-dev-flow/references/rules.md:115`). D07 does not say whether
percentages, ratios, and whole-unit counts may use float rounding (plan → Discovery, Weak points).

- The approved primitives are Decimal: `round2` and `roundUnitPrice` with `ROUND_HALF_UP`
  (`purchase/internal/purchase-order.shared.ts:232-236`) and the named scales of
  `forecast/discontinue/discontinue.calc.utils.ts`.
- Float rounding loses an exact tie: `Math.round(1.005 * 100) / 100` = `1` and `(1.005).toFixed(2)` =
  `"1.00"`, but `new Prisma.Decimal("1.005").toFixed(2)` = `1.01` (Bun 1.4.5, Prisma 7.9.1,
  measured 2026-11-25). The Prisma Decimal default rounding is `ROUND_HALF_UP`.
- The planning formulas mirror spreadsheet `ROUND(...)` cells (`lib/planning/forecast.formula.utils.ts:38-45`).
  Their results are approved (#314–#317).
- The repo has no ESLint. Before this decision, `apps/api/scripts/check-conventions.ts` ran ts-morph rules
  R001–R012; Decision 2 adds R013.
  R002 keeps its exemptions in a `Set` in the rule file (`conventions/r002-log-activity.ts:15`).

Sources: PostgreSQL, Numeric Types (<https://www.postgresql.org/docs/current/datatype-numeric.html>):
`numeric` is exact and recommended for money. Fowler, Money
(<https://martinfowler.com/eaaCatalog/money.html>): rounding to the smallest currency unit loses
pennies.

## Decision

1. **D07 scope.** Money, prices, rates, and fractional quantities are computed and rounded with
   `Prisma.Decimal` only. Percentages, ratios, and whole-unit FG counts of approved planning formulas
   may use float rounding. D07 lists them: forecast formulas, recipe BOM, outlet safety stock,
   `ss_ratio`, edar and acuan, sales analytics, and prodev recommendation.
2. **Rule R013 (`apps/api/scripts/conventions/r013-decimal-rounding.ts`, severity `error`).** In the
   enforced scope, R013 reports:
   - a property access `Math.round`, `Math.floor`, `Math.ceil`, or `Math.trunc` whose `Math` resolves
     to the global declaration (a call, an alias `const r = Math.round`, or an argument);
   - a destructuring of these members from `Math` (`const { round } = Math`);
   - a call `.toFixed(...)` whose receiver type is `number` or a number literal, through the type
     checker (L075). `Decimal#toFixed` and Decimal arithmetic never count.
3. **Scope.** `R013_SCOPES` = `src/modules/application/purchase/`. A later issue widens it.
4. **Exemptions.** `R013_EXEMPT` in the rule file holds `{ file, member, reason }` entries, as
   `R002_EXEMPT`. `file` is relative to `src/modules/application/`. An entry with an empty reason, or
   one that matches no reference, is an error. The first entry is
   `purchase/tracking/tracking.shared.ts`, member `round`, reason "whole days between dates".
5. **Limit.** R013 checks rounding only. Float arithmetic without a rounding call
   (`Number(decimal) * rate`) stays a D07 review item, and the D07 row says so.
6. **RM stock balances.** `inventory/rm/stock/stock.service.ts` accumulates GOOD, HOLD, REJECT,
   physical, and available quantities as `Prisma.Decimal` and converts each balance to a wire number
   once, after the sum, with `Number(value.toFixed(2)) + 0` (the `toQty` pattern of
   `qc/internal/qc.shared.ts:251`). The float `round2` goes away. The response shape and values do
   not change.
7. **Dead float helpers.** Delete `convertToIdr` (`master/exchange-rate/exchange-rate.utils.ts`) and its
   test, and the float `roundUnitPrice` of `packages/shared/src/lib/unit-price.ts`.
   `UNIT_PRICE_DECIMALS` and `UnitPriceSchema` stay.
8. **One validator.** Each local max-decimals helper in `@hris/shared` schemas calls
   `hasMaxDecimals(n)` from `packages/shared/src/lib/decimal.ts`. Each schema keeps its decimals and
   its message. No wire shape changes. The frozen snapshots in
   `packages/shared/src/purchase/po/compat-*/` stay unchanged ("Never edit").
9. **Docs.** D07, the rule catalog, and `docs/conventions/check-conventions.md` name R013: gate
   `machine` in the pilot scope, `review` elsewhere. The frontend rules state that display rounding
   is allowed and that formulas stay in the backend.

## Alternatives

| Option | Why not |
|---|---|
| ESLint `no-restricted-properties` ban on `Math.*` everywhere except one number module (reference repo `pengiriman-gudang`) | #435 forbids a blanket ban. The repo has no ESLint; R-rules already run in the gate |
| Integer-only (minor unit) money arithmetic | #435 AC4: the rule complements `Prisma.Decimal`. Columns are `Decimal(18,2)` and `Decimal(20,4)` |
| Detect `Number(<Decimal>)` in arithmetic | User choice Q3: more false positives and more exemptions. Kept as review (Decision 5) |
| Per-line exemption comment | User choice D1: an allowlist in the rule file keeps every exemption in one reviewed diff |

## Consequences

- A new `Math.*` rounding or a `Number#toFixed` in purchase code fails `bun run --cwd apps/api gate`.
- Display, pagination, progress, and time arithmetic outside the scope stay valid without an entry.
- The widening of `R013_SCOPES` needs its own issue and an inventory of each new folder.
- Approved formula results do not change; their existing tests are the guard.
