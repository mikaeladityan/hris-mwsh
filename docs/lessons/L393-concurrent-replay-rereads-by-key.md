# L393 — Re-read a lost idempotency race by its key

Retired: 2026-12-01. The premise was wrong: the replay lookup already re-read by scope and key and answered IDEMPOTENCY_CONFLICT for another hash. The fix worker proved it with a held-lock race test.

Date: 2026-12-01 · Area: backend · Source: review · Status: retired
Keywords: idempotency, replay, unique violation, race, S11, hash, conflict

## Symptom

The CODE reviewer reported a race in an adjust write. Two requests with one idempotency key and different payloads both pass the replay check. The loser gets a generic 409 instead of `IDEMPOTENCY_CONFLICT`.

## Cause

The report assumed that the catch of the unique violation re-read the stored row with the losing request hash. The code already re-read by scope and key.

## Rule

After a lost idempotency unique race, re-read by scope and key; another hash answers IDEMPOTENCY_CONFLICT.

## Guard

A held-lock route race test for both hashes. `backend-testing/references/integrity.md` shows the `IDEMPOTENCY_CONFLICT` test pattern.

## Evidence

The CODE review record of the original branch, finding S2-F1.
