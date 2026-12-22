# L591 — Discovery must read the legacy HRIS reference before design

Date: 2026-12-23 · Area: process · Source: user · Status: active
Keywords: discovery, legacy, reference, prd, design, business-rule

## Symptom

Module designs started before anyone read the legacy HRIS. A later gap review found business rules and features that the designs missed or contradicted.

## Cause

The legacy HRIS is the reference for business rules, but no flow step names it. Discovery used only the repo and the idea rows.

## Rule

Read the legacy HRIS sections of the module during discovery, before design starts.

## Guard

none yet. Follow-up: a step in `feature-discovery` that reads the "Input: legacy HRIS PRD §N" of the backlog row. See `docs/product-context.md` → Legacy HRIS reference.

## Evidence

User relay of 2026-12-23, "Process lessons". Decision record: `docs/prd/legacy-alignment.md`.
