# L581 — Codex medium reviewer stops early on large slices

Retired: CODE review slices run at effort high (L557) as pasted excerpts, never line ranges (L597) (2026-12-24).

Date: 2026-12-22 · Area: review · Source: review · Status: retired
Keywords: review, codex, luna, slice, medium, blocked

## Symptom

In the Settings DESIGN review rounds r1 and r2, `codex:gpt-6-luna` at effort medium answered BLOCKED with no findings on slices of three to five module doc files. The same model and effort finished every slice from r3 on.

## Cause

A medium-effort reviewer reads a large slice in long chunks, runs out of its working budget, and stops before it writes a verdict.

## Rule

Give a medium-effort Codex reviewer slices of one or two files with line ranges.

## Guard

none yet. Fold into `orchestrator/references/review-loop.md` (slice size per effort) in a later fold.

## Evidence

`docs/reviews/2026-12-22-settings-design-r1.md`, `r2.md` (BLOCKED), `r3.md` to `r5.md` (slices of one or two files with 120-line reads).
