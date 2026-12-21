# L209 — Revocation entry TTL covers the longest token

Retired: 2026-11-25. ADR 0010 supersedes this lesson: revocation no longer writes Redis entries, and `auth-revocation.ts` with `REVOCATION_TTL_SEC` is gone (L276).

Date: 2026-11-20 · Area: security · Source: review · Status: retired
Keywords: revocation, ttl, redis, act-as, access-token, logout, S25

## Symptom

Audit r4 finding r4-f1-F2 (Codex): "Account revocation keys expire after `ACCESS_TOKEN_TTL_SEC + 60`, while act-as tokens can expire 60 minutes after issuance." An act-as token issued before a password reset was refused while the key lived, then accepted again.

## Cause

The TTL was sized from the normal access token only. The act-as token ends with its session (`ACT_AS_SESSION_MAX_MS`), so it can outlive the entry that refuses it.

## Rule

Keep every revocation entry alive as long as the longest token it ends, act-as tokens included.

## Guard

Test `auth.access-revocation.test.ts` → "every revocation key outlives the longest access token, act-as included (r4-f1-F2)"; one constant `REVOCATION_TTL_SEC` in `apps/api/src/lib/auth-revocation.ts`. Owner skill line: none yet (the next lessons fold, on its own `docs/` branch).

## Evidence

Fix `d866bb861` (A13). Review: `docs/reviews/2026-11-20-purchase-order-tracking-code-audit-r4.md`. Issue #387.
