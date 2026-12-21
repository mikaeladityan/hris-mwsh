# L569 — Probe a library input limit with every character class before stating it

Date: 2026-12-17 · Area: backend · Source: verify · Status: active
Keywords: limit, probe, bun, presign, encoding, content-disposition, s3

## Symptom

The plan stated the Bun presign limit as `encodeURIComponent(header).length > 512`. A helper built on that rule still failed the real Bun presign for a 255-character ASCII name. The RED test of T1 showed it.

## Cause

The first probe used only letters, spaces, `%`, and `é`. `encodeURIComponent` and Bun encode those the same way. Bun also encodes `' ( ) * !`, which `encodeURIComponent` keeps raw, so the probe could not see the difference.

## Rule

Probe a library input limit with every character class before you write the limit as a rule.

## Guard

`apps/api/src/test/lib/s3.presign-limit.test.ts` signs real Bun presigned URLs with Mandarin, emoji, `' ( ) *`, and long ASCII names. A Bun upgrade that changes the limit fails it.

## Evidence

Plan `docs/plans/2026-12-17-s3-presign-long-filename.md` (T1 ledger row, deviation); probes `/tmp/s3-presign-long-filename/probe2.ts` and `probe4.ts`; commit 7038ec633.
