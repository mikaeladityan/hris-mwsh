# L605 — Restoring an unset env var stored the string undefined

Date: 2026-12-24 · Area: tooling · Source: verify · Status: active
Keywords: env, TZ, undefined, restore, bun-test, leak

## Symptom

The new `lessons.test.ts` test saved `process.env.TZ`, set `Asia/Jakarta`, and restored it with `process.env.TZ = savedTz`. A probe under `bun test` printed `TZ= undefined` before and `after= "undefined"` after. The CODE review (round 1) approved it.

## Cause

`bun test` starts with `TZ` unset. Assigning `undefined` to a `process.env` key stores the string `"undefined"`. Every later test file in the same `bun test` process then runs with `TZ="undefined"`.

## Rule

Restore an env var that was unset with delete; assigning undefined stores the string undefined.

## Guard

`lessons.test.ts` → `createLesson without a date stamps the local date, not the UTC date` deletes `TZ` when it was unset and asserts `process.env.TZ` equals the saved value. Fold into `frontend-testing` and `backend-testing` (test isolation) in a later fold.

## Evidence

Probe `/tmp/lessons-date/probe/tz.test.ts` (`after= "undefined"`); fix in the commit that adds this lesson on `bugfix/lessons-local-date`.
