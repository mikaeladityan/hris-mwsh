# 0030 Cross-feature imports: two lanes and the S1 allow list

Status: Accepted (user, Ready stop of 2026-12-08, questions QA0–QA7; branch `bugfix/sop-gate-gaps`). Docs approved with the plan in the start bundle.
Plan: [2026-12-08-stock-module-refactor](../plans/2026-12-08-stock-module-refactor.md) (BR21, BR22, BR36; AC31–AC35, AC52).

## Context

Rule A02 (`.agents/skills/backend-dev-flow/references/rules.md`) says a service never imports another top-level feature: "share through `src/lib/` or `@hris/shared`". Rule A08 says `src/lib/**` stays business-agnostic and never imports `src/modules/**` (gate B1, `apps/api/src/test/arch/dependencies.arch.test.ts:5-6`). Gate S1 (`slices.arch.test.ts`) found 30 cross-feature imports. They sit in `apps/api/src/test/arch/s1-baseline.ts` as debt.

The two rules conflict for domain code. A helper that holds a domain rule cannot go to `src/lib/` if "business-agnostic" is read strictly. The code already shows the rule is read loosely: `lib/stock-ledger.ts`, `lib/item-stock-ledger.ts`, `lib/recipe-usage.ts`, `lib/recipe-write.ts`, `lib/warehouse-destination.ts`, and `lib/planning/` hold domain code and import no module. B1 passes.

A lift to `src/lib/` also has a cost: a helper drags its imports into `lib`, and `lib` may not import modules. The size of that closure (relative imports inside `src/modules`, measured on 2026-12-08) separates the groups:

| Group | Helper | Closure |
|---|---|---|
| G1 | `forecast/internal/sign-off/*` | 29 files, 4,268 lines (forecast and purchase) |
| G2 | `forecast/rm/internal/rm-work-order.shared.ts` | 33 files, 4,601 lines |
| G3 | `qc/incoming/internal/incoming-arrival*.shared.ts` | 8 files, 1,245 lines |
| G4 | `purchase/internal/purchase.coverage.{shared,utils}.ts`, `purchase-document-number.shared.ts` | 3 files, 382 lines (purchase only) |
| G4 | `purchase/internal/reject-followup.shared.ts` | 5 files, 1,438 lines |
| G5 | `master/exchange-rate/exchange-rate.service.ts` | 3 files, 205 lines (master only) |
| G6 | `suppliers/sheet/sheet.queue.ts` | 2 files, 93 lines (suppliers only) |
| G7 | `production/recipe/import/import-marker.service.ts` | 1 file, 32 lines (production only) |

The module graph has cycles today: `purchase` ↔ `qc` (G3 and G4) and `purchase` ↔ `forecast`. A rule that only forbids cycles would fail.

## Decision

1. **Two lanes.** A group follows the lane that its closure allows.
   - Lane L (lift). When the helper and its imports belong to one top-level feature, move them to `src/lib/<topic>` (or `src/queues/<topic>.queue.ts` for a queue helper). The consumers import the lib file. Groups: G4 coverage trio → `src/lib/purchase-coverage/`; G5 → `src/lib/exchange-rate.ts`; G6 → `src/queues/supplier-sheet.queue.ts` (own payload type, as `queues/fg-sheet.queue.ts:7-9`); G7 → `src/lib/recipe-import-marker.ts`.
   - Lane E (declared provider edge). When the closure crosses features or is large, the code stays with its owner. The importer reaches it through a declared edge. Groups: G1, G2, G3, and G4 `reject-followup`.
2. **Rule text.** A08 says: "`src/lib/**` imports no module (B1). It may hold domain code that two or more top-level features need, when the caller passes the database client." A02 says: "A service does not import another top-level feature unless the pair is a declared provider edge of ADR 0030. A shared helper goes to `src/lib/`, `src/queues/`, or `@hris/shared` (lane L)."
3. **S1 allow list.** The end state: `s1-baseline.ts` is empty (or deleted). The sequence: while the plan runs, `s1-baseline.ts` keeps the 7 imports of lane L, because they still exist; each lane L task deletes its rows when it lifts the helper (plan T16: 4 rows of G4, T17: 1 row of G5, T18: 2 rows of G6 and G7). A new file `apps/api/src/test/arch/s1-allowed-edges.ts` lists the declared edges. Each entry has: `from` (importer path prefix), `to` (target path prefix), `reason`, and `doc` (the module doc that records it). S1 passes an import when an entry matches its importer and its target. An entry that matches no import fails the gate (stale). A new import between two features fails unless a new entry, with a recorded decision, exists.
4. **The edges E1–E6** (E6 added by item slice S9a; the counts below are for E1–E5) (23 imports after the lifts; 7 imports leave with lane L; 26 after the back-merge of PR #879, 2026-12-10: PO Tracking reads the arrival destination options through E4, `qc/incoming/internal/incoming-destination.shared.ts`):

| # | From → to | Imports | Reason | Record |
|---|---|---|---|---|
| E1 | `prodev/` → `forecast/internal/sign-off/` | 9 | The Recommendation sign-off gate is one domain shared by forecast, prodev, and purchase | [wo-signature](../modules/forecast/wo-signature/README.md) SOP decisions |
| E2 | `purchase/po/` → `forecast/internal/sign-off/` | 8 | Same gate; PO candidates approve and revoke through it | wo-signature SOP decisions |
| E3 | `purchase/po/candidates/` → `forecast/rm/internal/rm-work-order.shared.ts` | 1 | The approve runs in the candidates transaction on the RM work order rows | wo-signature SOP decisions |
| E4 | `purchase/tracking/` → `qc/incoming/internal/` | 4 | Tracking creates the arrival incoming, a QC write in the tracking transaction | [purchase tracking](../modules/purchase/tracking/README.md) SOP decisions |
| E5 | `qc/incoming/` → `purchase/internal/reject-followup.shared.ts` | 1 | QC decisions create and void reject follow-ups of the PO | purchase tracking SOP decisions |
| E6 | `prodev/` → `item/item-create.shared.ts` | 1 (implemented, S9a T10) | Prodev creates the `NEW_LAUNCHING` FG items of a Projection in its transaction, in one batch; item create owns SKU uniqueness and normalization. The file sits in the item module root (no new `internal/` folder). Recipe lines need no edge: `src/lib/recipe-write.ts` is lane L (item slice S9a, user 2026-12-16; design r1) | [prodev items](../modules/prodev/items/README.md) SOP decisions |

   The lift of the coverage trio (lane L) removes the edge `qc/incoming` → `purchase/internal/purchase.coverage.*`, so the `qc` → `purchase` direction shrinks to the single edge E5. The integration `purchase-order` service imports the coverage code from `src/lib/purchase-coverage/` after the lift. S1 does not read `modules/integration`.
5. **`internal/` folders.** E1–E5 are the recorded decision that rule A01 requires for the `internal/` folders that keep an edge (`forecast/internal`, `forecast/rm/internal`, `purchase/internal`, `qc/incoming/internal`). A new `internal/` folder needs its own recorded decision.

```mermaid
flowchart LR
  subgraph lanes["After the refactor"]
    prodev --> |E1| fsign["forecast/internal/sign-off"]
    purchasepo["purchase/po"] --> |E2| fsign
    purchasepo --> |E3| frmwo["forecast/rm/internal/rm-work-order"]
    ptrack["purchase/tracking"] --> |E4| qcin["qc/incoming/internal"]
    qcinc["qc/incoming"] --> |E5| prej["purchase/internal/reject-followup"]
  end
  qcinc -.-> lib1["lib/purchase-coverage"]
  forecastrm["forecast/rm"] -.-> lib1
  integration -.-> lib1
  inventoryrm["inventory/rm"] -.-> lib2["lib/exchange-rate"]
  master --> lib2
  invfg["inventory/fg/builder"] -.-> q1["queues/supplier-sheet.queue"]
  suppliers --> q1
  itemret["item/retention"] -.-> lib3["lib/recipe-import-marker"]
  production --> lib3
```

## Consequences

- At the end of the plan S1 has no baseline: `s1-baseline.ts` is empty (or deleted), and only `s1-allowed-edges.ts` holds the five lane E edges (between T7 and T18, `s1-baseline.ts` temporarily holds the seven lane L rows, which the lifts T16, T17, and T18 delete; `s1-allowed-edges.ts` never holds them). The five edges are decisions, not debt. A sixth edge needs an entry and a doc link.
- Lane L changes import paths in the listed consumers only. The helpers take the database client as a parameter (ADR 0005) or import `config/prisma`, as the files do today.
- The module graph keeps the one-way direction `prodev, purchase → forecast`. One cycle remains, `purchase` ↔ `qc` (E4 and E5). Both edges are declared. E5 is a single-function dependency (`reject-followup`).
- The lifted files lose their `.shared.ts` module location. Their tests move with them (`apps/api/src/test/lib/`).
- A08's text matches what B1 checks.

## Related rule decisions of the same branch

Recorded in the plan (BR25, BR26, BR33–BR35) and in `backend-dev-flow` and `frontend-dev-flow` rules: FA05 bans every `../../` import; FA06 counts literal keys in `invalidateQueries`; FD04 uses one lenient search helper for every `validateSearch`; A06 allows `advisoryLockPrisma` in `src/config/prisma.ts`; N1 refuses a `shared/` folder and a new `internal/` folder under `src/modules`.

## Alternatives

| Option | Why not |
|---|---|
| Lift every group to `src/lib/` | G1 and G2 drag 4,268 and 4,601 lines of forecast planning and purchase code into `lib`. B1 fails unless all of them move, and `lib` becomes a second business layer |
| Merge each shared domain into one top-level feature | Moves prodev services into forecast, or the reverse. The largest change; it removes a module boundary the docs describe |
| Keep the 30 entries as baseline debt | The goal of the user is an empty baseline. A baseline that never shrinks hides decisions |
| A rule that forbids only cycles | Fails today: `purchase` ↔ `qc` and `purchase` ↔ `forecast` |

## Revisit triggers

- A sixth edge request, or an edge that grows beyond one helper family.
- A lane L helper that imports a module (B1 fails): move it back to lane E or lift its closure.

## Sources

- ADR [0005 Dependency direction and injection](0005-dependency-direction.md).
- `apps/api/src/test/arch/dependencies.arch.test.ts:5-6` (B1), `apps/api/src/test/arch/slices.arch.test.ts` (S1), `apps/api/src/test/arch/s1-baseline.ts`.
- Discovery of the plan: Codebase findings, "SOP architecture groups".
