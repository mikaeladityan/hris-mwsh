# L210 — A post-commit revocation write is repairable by retry

Retired: 2026-11-25. ADR 0010 supersedes this lesson: no post-commit Redis revocation write exists, so no retry repair is needed (L276).

Date: 2026-11-20 · Area: security · Source: review · Status: retired
Keywords: revocation, redis, retry, idempotent, logout, commit, 503, S25

## Symptom

Audit r4 finding r4-f1-F1 and r5 finding r5-g1-F1 (Codex): after a logout committed the revocation and the Redis write failed (503), a retry "sees the revoked row, returns ... and never retries the Redis write", so the old access token stayed valid.

## Cause

The retry decided from the database row alone. The row was already revoked, so the retry treated the work as done, though the second effect (the Redis entry) never landed. A rotated token hid the case a second time.

## Rule

When a revocation writes Redis after its commit, let a retry of the same request repeat that write.

## Guard

Tests in `auth.access-revocation.test.ts`: "a logout retry after a failed Redis write writes the family entry and ends the access token (r4-f1-F1)" and "a logout retry with a token rotated by a refresh that won the lock writes the family entry (r5-g1-F1)". Owner skill line: none yet (the next lessons fold).

## Evidence

Fixes `d866bb861` (A13) and `215b322ba` (A14). Reviews: `docs/reviews/2026-11-20-purchase-order-tracking-code-audit-r4.md`, `-r5.md`, `-r6.md`. Issue #387.
