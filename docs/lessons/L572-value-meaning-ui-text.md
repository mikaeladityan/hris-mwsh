# L572 — Stale UI prose after a value changes meaning

Date: 2026-12-17 · Area: process · Source: browser · Status: active
Keywords: plan, meaning, prose, docs-panel, stale-text, qty, integration

## Symptom

Live browser QA of item slice S11 found stale text in the web integration docs block "Aturan stok outlet". It said that `qty` counts GOOD only and follows the stock month. The field description on the same panel already said GOOD + RETURN, so the panel contradicted itself (QA finding Q7).

## Cause

The plan greps found every caller of the removed fields (`slug`, `fg_slug`). They found no prose that explains what `qty` means. The fe task targeted the field names. The CODE review slices checked only the changed lines, so an untouched paragraph kept the old meaning.

## Rule

Before a plan changes a read value's meaning, grep UI and docs prose about it; give each hit a task.

## Guard

A line in `.agents/skills/feature-plan/references/plan-checks.md` (Ownership and callers) next to L174. The web panel test now asserts the stock rules name RETURN and no month rule.

## Evidence

Fix `00a979823` (dispatch `ctx_ce8219fcb1a6`), test `apps/web/src/test/integration-client/integration-docs.panel.test.tsx`; QA report `docs/qa/2026-12-17-item-s11-integration.md` (Q7); screenshot r2-S7 in the QA run.
