# L594 — A change under apps/api needs a security evidence file

Date: 2026-12-23 · Area: security · Source: verify · Status: active
Keywords: security, evidence, check:security, chore, apps/api, docs/reviews

## Symptom

A chore branch touched `apps/api`. `check:security` failed because the branch had no security evidence file.

## Cause

The agent treated the job type "chore" as exempt. The check looks at the changed paths, not at the job type.

## Rule

Add the security evidence file for any change under apps/api, also for a chore.

## Guard

`bun run check:security` fails without the evidence file (`AGENTS.md` → Definition of done). A line in `chore` planning is a follow-up.

## Evidence

User relay of 2026-12-23, "Process lessons". Evidence files: `docs/reviews/*-security.md`. Related: L098.
