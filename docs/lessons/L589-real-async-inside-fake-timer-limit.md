# L589 — Real async work inside a promise that a fake timer limits makes a race

Date: 2026-12-22 · Area: frontend · Source: verify · Status: active
Keywords: fake-timers, crypto.subtle, advanceTimersByTimeAsync, race, flaky, settleWithin, vitest, web-push

## Symptom

The full web gate failed one test once: the BR40 test in `push-browser.drop.test.ts`, with "expected undefined to be ENDPOINT_HASH" at line 69. Three later full runs passed. The file alone always passed.

## Cause

`dropPushSubscription` hashes the endpoint with the real `crypto.subtle.digest`. The hash runs inside the promise that `settleWithin` limits. The digest is real async work, not a microtask. `vi.advanceTimersByTimeAsync` flushes only microtasks. Under load, the fake 2-second limit could fire before the hash existed.

## Rule

Wait on a real promise for the real async step before you advance a fake timer that limits it.

## Guard

The test now waits for a promise that `unsubscribe` resolves, which proves the hash exists, before it advances the fake time. A skill line is a follow-up for `frontend-testing`.

## Evidence

Test: "stops waiting for a slow unsubscribe after 2 seconds and still answers the hash" in `apps/web/src/test/me/notification/push-browser.drop.test.ts`. The race did not reproduce in 40 runs under CPU load. The old test and the fixed test each had 0 failures. The gate log of the `feature/hr-core` branch holds the failure. Plan: `docs/plans/2026-12-22-web-push-drop-timer.md`.
