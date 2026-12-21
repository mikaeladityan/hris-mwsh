# L419 — The full API suite needs a Redis on 6379

Retired: 2026-12-02. Duplicate of L378 on staging. The same rule was L367 on main.

Date: 2026-12-02 · Area: tooling · Source: verify · Status: retired
Keywords: redis, 6379, isolation, AC5, full-suite, docker, test-parallel, parallel-redis-isolation

## Symptom

The O7 baseline of po-number-format ran `backend-verify`: 8737 pass and 1 fail.
The failing test was the AC5 case of `parallel-redis-isolation.test.ts`.
Its error was `Connection is closed`.

## Cause

The test proves that parallel workers write no key to the shared Redis on 6379. This host had no Redis on 6379.
The test Redis ran in Docker on 6380, and another app's Redis used 56379.
A rerun of only `src/test/isolation/` is no proof, because its assertions need the parallel workers of the full run.

## Rule

Before the full API suite, check that a Redis answers on 6379; the AC5 isolation test connects there.

## Guard

none yet. A preflight line in `backend-verify` (step `test`) is a fold candidate.
This run used a throwaway Redis container `pnf-shared-redis` (redis:7-alpine) on 127.0.0.1:6379 without persistence.

## Evidence

Logs `/tmp/po-number-format/o7-backend-verify.log` (1 fail) and `o7-api-test2.log` (8738 pass, 0 fail, 0 keys on 6379); plan ledger row "baseline O7".
