# L574 — List target CHECKs first

Date: 2026-12-17 · Area: backend · Source: build · Status: active
Keywords: migration, script, check, owner, identity, lead_time, item_id, adr-0029, s12

## Symptom

The S12 design said the script fills `item_id` and keeps the old key until S12d. The DESIGN review approved it.
Workers then found three target rules that the design missed. CHECK `*_owner_check` allows one key per row on 22
tables. CHECK `*_identity_check` allows `item_id` only on `stock_domain` ITEM. CHECK `item_suppliers_lead_time_check`
refused 4 development rows with lead time 0 and rolled the first rehearsal back.

## Cause

The design read the unique keys and the FKs of the target tables, not their CHECK constraints. `schema.prisma` does not
show CHECKs, and ADR 0029 item 3 states the owner rule only in prose.

## Rule

List every CHECK and trigger of each target table before a design moves rows into existing tables.

## Guard

The S12a dry run lists one blocker per target rule (`docs/modules/item/release/data.md` §4) and the rehearsal on a
development clone runs the real apply (plan T10). No script check yet.

## Evidence

Plan `docs/plans/2026-12-17-item-s12a-migration-script.md` ledger (T6, T10, T12 reports); README Clarifications Q21, Q22.
