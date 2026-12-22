# L582 — Contract lock skipped sqlc generate after the migration

Date: 2026-12-22 · Area: database · Source: verify · Status: active
Keywords: contract, lock, sqlc, models, migration, gate

## Symptom

The Settings contract lock commit `2434d27` passed the contract gate and both type checks. Then `bun run --cwd apps/api gate` failed at `sqlc:diff`. The `store/models.go` files of eight sqlc packages missed the new tables.

## Cause

sqlc generates every table of `apps/api/migrations/` into each store package. The plan T6 Verification listed no `apps/api gate` and no `sqlc generate`, so the worker never ran them. Flow §6.2 step 3 names the step; the worker spec did not quote it.

## Rule

Run go tool sqlc generate and the apps/api gate in every contract lock that adds a migration.

## Guard

none yet. Fold into `feature-plan` rule 2 (contract lock Verification lists `bun run --cwd apps/api gate` when tables change) in a later fold.

## Evidence

`docs/plans/2026-12-22-settings.md` ledger rows `rerun T6` and `fix T6 F1`; amended lock `d6d69ec`.
