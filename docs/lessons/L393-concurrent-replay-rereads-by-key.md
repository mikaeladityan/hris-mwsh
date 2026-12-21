# L393 — Re-read a lost idempotency race by its key

Retired: 2026-12-01. The premise was wrong: `findAdjustReplay` already re-reads by scope and key and answers IDEMPOTENCY_CONFLICT for another hash (`stock-write.shared.ts:44-49`). The fix worker proved it with a held-lock race test.

Date: 2026-12-01 · Area: backend · Source: review · Status: retired
Keywords: idempotency, replay, P2002, race, S11, hash, conflict

## Symptom

The CODE reviewer found a race in the item stock adjust. Two requests with one idempotency key and different payloads both pass the replay check; the loser gets 409 `STOCK_POSTING_CONFLICT` instead of `IDEMPOTENCY_CONFLICT`.

## Cause

The catch of the unique violation re-read the stored movement with the losing request hash, so it found nothing and fell through to a generic conflict.

## Rule

After a lost idempotency unique race, re-read by scope and key; another hash answers IDEMPOTENCY_CONFLICT.

## Guard

None yet. The fix of `feature/live-stock` adds a held-lock route race test for both hashes. The records task adds this rule to `backend-testing/references/integrity.md`.

## Evidence

`docs/reviews/2026-12-01-item-stock-live-code-be-r1.md` → S2-F1.
