# L571 — Restore a spy on a shared Bun prototype in afterAll

Retired: `apps/api` no longer runs `bun test`; the Bun `S3Client` spy and its test files are gone (2026-12-22, ADR 0031).

Date: 2026-12-16 · Area: backend · Source: verify · Status: retired
Keywords: spyOn, prototype, S3Client, mockRestore, afterAll, leak, ci, presign

## Symptom

CI `backend-integration` of PR #991 failed in `apps/api/src/test/lib/s3.presign-limit.test.ts:44`: "Received function did not throw / Received value: https://bucket.r2.dev/test/id/uuid.webp?sig=abc". The local parallel run had passed.

## Cause

`apps/api/src/test/lib/s3.test.ts` spied on `S3Client.prototype.file` and never restored it. In one process without `--isolate`, a later file got the mock instead of the real Bun presign. The `not.toThrow()` checks then passed against the mock, so the leak also hid a broken guard.

## Rule

Restore every spy on a shared Bun prototype in afterAll; later files in the process need the real method.

## Guard

`afterAll(() => fileSpy.mockRestore())` in `s3.test.ts`; the "untrimmed Mandarin header is the case Bun rejects" test in `s3.presign-limit.test.ts` fails whenever the mock leaks (checked with both files in one `bun test` process).

## Evidence

PR #991 CI run on 418f3b176 (`backend-integration`); local repro with `bun test` (no `--isolate`) on copies of both files: 29 pass, 1 fail before, 30 pass after.
