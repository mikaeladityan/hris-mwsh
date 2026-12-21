# 0019 Golden fixtures for critical calculations

Status: Accepted (2026-11-26, T15; proposed 2026-11-26, branch `feature/golden-fixtures-forecast-safety-stock`; plan
`docs/plans/2026-11-26-golden-fixtures-forecast-safety-stock.md`, issue #431, absorbs #437).

## Context

- A test that takes its expected value from the implementation passes when the formula is wrong.
  `apps/api/src/test/prodev/forecast/forecast.service.test.ts:60-66` does this for the Forecast FG
  MODEL safety stock.
- The MODEL chain is split: pure functions in `apps/api/src/lib/planning/forecast.formula.utils.ts`,
  and a composition in `forecast/internal/forecast.run.shared.ts`: the defaults Z 1.65 and lead time
  30 (:182-183), the MAE fallback, SS ratio, system ratio (:180-188), and the 2-decimal SS ratio
  rounding (:447).
- A09 keeps the planning files free of I/O and clock reads (`calc-purity.arch.test.ts`).
- The API tests already import JSON with `with { type: "json" }` (`production-fixtures.test.ts:3-5`).
- `sop-gate.yml` runs `check-positions.ts` from the BASE checkout and fetches the PR head as data
  only (:91-130). Its `pull_request` types have no `labeled` or `unlabeled` (:28-29).
- CI is blocked today (the last SOP Gate runs fail in 5–6 s). ADR 0018 set the precedent: a
  `scripts/` check with its tests in `scripts/__tests__`, run by `branch-finish`.

## Decision

1. **Folder.** `apps/api/src/test/golden/` holds every golden fixture set of the API. It holds only
   `<calculation>.json` (data) and `<calculation>.golden.test.ts` (the runner). The first set is
   `model-safety-stock`.
2. **Data format.** One JSON file per calculation. A JSON file cannot import code, so no expected
   value comes from the implementation by an import (BR11). The file has:
   - `calculation`, `rules_doc` (the doc that defines the BR IDs, here the plan file), and
     `inventory`: the existing literal tests of the same rules, as `{ rule, test }` (BR17).
   - `cases`: an array. Each case has these fields:
     - `id` (unique, stable), `ac`, and `rules` (BR IDs found in `rules_doc`).
     - `tags`: `boundary`, `missing_data`, `rounding`, `large_value`, or `normal`.
     - `subject`, `inputs`, and `intermediate` (steps: text, value, rounding).
     - `expected` (field → `{ value, precision }`) and `stored` (optional: column → 2-decimal text, BR8).
     - `approved_by`, `approved_on` (ISO date), and `change_reason` (a non-empty text).
     A first approval names its source, for example "first approval, #431". BR15a applies to
     added and changed cases.
   - A retired case keeps its `id` and gets `retired: { reason, approved_on }`. The runner does
     not run it. Nobody deletes a case.
3. **Pure helper (BR19).** `resolveModelSafetyStock` in `forecast.formula.utils.ts`. Input: engine
   MAE, the normalized first forecast, the last actual, the Z value or null, the lead time or null,
   and `useLeadTime`. Output: MAE, the Z value and lead time used, LTF, safety stock quantity, SS
   ratio, the rounded SS ratio, system ratio, and its out-of-range flag. It applies the defaults
   with `??`, so a lead time of 0 stays 0. `roundSafetyStockRatio` holds the :447 rounding, and
   the run calls it there. The run keeps its Decimal-to-number conversion, its 400 and skip
   branches, and its storage. No formula, rounding, or default changes.
4. **Runner.** `model-safety-stock.golden.test.ts` reads the JSON and runs each case through its
   `subject`: `resolveModelSafetyStock`, `resolveFinalForecast`, or `allocateStock`. It compares
   each expected field with `toBeCloseTo(value, precision)`; the default precision is 6. A rounded
   field (for example the rounded SS ratio) uses precision 2. The runner does not compare `stored`
   values; Decision 4a does.
4a. **Storage check (BR8).** `apps/api/src/test/forecast/forecast.run.golden-storage.test.ts` reads
   the cases that have `stored` values. It calls the exported `processRunChunk`
   (`forecast.run.shared.ts:304`) on the test database with the case inputs as `rowsByFg` and
   `safetyStockSeeds`, then reads the written `forecasts` and `fg_safety_stocks` rows. Each stored
   column equals its 2-decimal text. This proves the PostgreSQL `numeric(18,2)` rounding at the
   half-cent cases (20.625 → 20.63) and the allocation case (293.30999999999995 → 293.31).
5. **Local shape check (BR12, BR14).** `apps/api/src/test/arch/golden-fixtures.arch.test.ts`, in
   `gate`. It fails and names the file or case ID when the folder holds another file type, a JSON
   file has no runner, a case misses a required field, an `id` repeats, a `rules` ID is not in
   `rules_doc`, `approved_on` is not a date, or the set lacks one of the tags `boundary`,
   `missing_data`, `rounding`, `large_value` (BR16).
6. **Diff check (BR13, BR15, BR15a).** `scripts/check-golden-fixtures.ts`, run as
   `bun run check:golden`. Default range: the merge base with `origin/main` to `HEAD`. It parses
   each golden JSON at base and head and compares the cases by `id`:
   - a new case needs a non-empty `change_reason` and an `approved_on` (BR15a);
   - a changed case needs a non-empty `change_reason` and an `approved_on` that differ from base;
   - a removed case fails (retire it instead);
   - with `--labels-env <NAME>` (CI only): the script reads a JSON array of label names from that
     environment variable. Any changed path under the folder needs the label
     `golden-fixture-approved`: a runner and set metadata count, not only cases (review F1).
   - a set above 1,000,000 bytes fails before parsing (review F4).
     The script parses the value as data and never passes it to a shell.
   Tests: `scripts/__tests__/check-golden-fixtures.test.ts`.
7. **CI wiring.** `sop-gate.yml` adds `labeled` and `unlabeled` to the `pull_request` types. The
   `positions` job gets one more step, "Golden fixtures (checker from the base)". It runs the
   base copy of the script, and skips when the base has no script yet. The step gets the labels,
   SHAs, and refs only through `env:` (for example `PR_LABELS: ${{ toJSON(github.event.pull_request.labels.*.name) }}`).
   No `${{ }}` expression appears inside `run:`, so a hostile label cannot inject shell code
   (GitHub, "Security hardening for GitHub Actions" → script injections). The PR cannot rewrite
   its own checker. No new job and no `ci-ok` change.
8. **Rule.** A new row `T13 — Golden fixtures for critical calculations` in
   `.agents/skills/backend-dev-flow/references/rules/testing.md` and `rules.md`, gate `machine`
   (the arch test and `check:golden`). `backend-testing` and `docs/conventions/testing-policy.md`
   describe the format and the approval. `branch-finish` §1, the flow §8.2 table, and the
   "Before push" row of `docs/conventions/check-conventions.md` name `check:golden`.
9. **Prodev test (BR20).** The test keeps `runForecastEngine` for the forecast and the engine
   MAE. It states BR1 and BR2 inline with literal Z and lead time values, and imports none of
   `resolveMae`, `leadTimeFactor`, `safetyStockQty`.

Rules: A09 (the helper stays pure; `forecast.formula.utils.ts` is already in the P1 list), A08 (the
helper lives in `src/lib/` and imports no module), D07 (float rounding of a ratio is allowed, ADR
0016), T05 (a retired case is an approved removal with a reason, not a skip to get green), T13 (new).

```mermaid
flowchart LR
    J[model-safety-stock.json] --> R[golden runner]
    R --> H[resolveModelSafetyStock]
    R --> F[resolveFinalForecast]
    R --> A[allocateStock]
    S[forecast.run.shared.ts] --> H
    J --> T[arch test: shape, tags, BR IDs]
    J --> D[check:golden: diff vs base, label in CI]
```

## Alternatives

| Option | Why not |
|---|---|
| TS literal data (`as const`) | Needs an AST import check for BR11; the diff check must evaluate TS at two commits. User choice: JSON |
| One fixture folder per module | Each module adds a protected path to CI and T13. User choice: one folder |
| Only the existing pure functions | Leaves the :447 rounding and the defaults untested (plan Q5) |
| Label check only | In solo mode the PR author sets the label; it checks nothing in the content (plan Q6) |
| A new CI workflow | #431 asks to extend `sop-gate.yml` |
| Exact double comparison | The expected value then has to be a full IEEE double from another tool. User choice: precision per field |

## Consequences

- A formula change fails the runner until a case changes with a reason and a new approval date.
- Each label event reruns the whole SOP Gate, because the trigger types are per workflow.
- **Limit:** the first PR runs the base checker, which does not exist yet, so CI skips the step on
  this branch. `check:golden` runs locally in `branch-finish`.
- **Limit:** `approved_by` and the label record intent, not consent. The user's answer in the plan
  stays the proof of approval.
- **Limit:** the runner cannot prove that a person computed a value by hand. Review and the
  `intermediate` steps carry that.

## Amendment 2026-12-22 (Go API)

The Go API (ADR 0031) replaced the TypeScript API, so Decisions 1, 5, and 6 change as follows.

- Decision 1: each set lives in a `testdata/golden/` folder of the package that owns the calculation, under
  `apps/api/internal/`. The runner is a Go test `<calculation>_golden_test.go` in the owning
  package. It reads the set from `testdata/golden/`. Go ignores a `testdata` folder, so the runner
  cannot live there. The `model-safety-stock` set left with the old API.
- Decision 5: the TypeScript arch test is gone. No Go shape check exists yet; this stays open.
- Decision 6: `scripts/check-golden-fixtures.ts` reads every `testdata/golden/` folder and every `*_golden_test.go`
  runner under `apps/api/internal/`.
  The rest of Decision 6 and Decision 7 stay the same.
