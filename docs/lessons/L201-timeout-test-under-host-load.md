# L201 — A statement-timeout test fails under host load

Retired: 2026-11-25. Plan `docs/plans/2026-11-24-forecast-group-load-timeout.md` traced the 57014 failure to stale planner statistics after a large seed ([Likely]). Its fix `aeff62271` (`ANALYZE` after the seed) passed 5 of 5 full runs at 6 workers. A rerun after the load drops would hide that cause.

Date: 2026-11-20 · Area: backend · Source: verify · Status: retired
Keywords: statement_timeout, 57014, load, flaky, forecast-group, member caps, parallel sessions, full gate

## Symptom

The final `bun run --cwd apps/api test` on `a0e73dfd6` gave 6429 pass, 2 fail. Both failures were "member caps" cases in `apps/api/src/test/integration/forecast-group.service.test.ts` with Postgres `57014 canceling statement due to statement timeout`. The baseline on the same code had 0 fail.

## Cause

The service sets `SET LOCAL statement_timeout = '5s'` (`forecast-group.service.ts:88`). Two peer sessions ran `prisma generate` and `tsc` at the same time; host load reached 23. The heavy AC19 and AC21 queries then needed more than 5 s. The branch did not touch the file or the service.

## Rule

When a statement-timeout test fails during the full gate, check host load, then rerun that file after load drops.

## Guard

None yet. Candidate skill line for `backend-verify` at the next fold: check `uptime` before you treat a 57014 failure as a regression. Never raise the timeout or skip the test to get green.

## Evidence

Plan `docs/plans/2026-11-20-purchase-ready-wo-endpoint-removal.md`, ledger rows `verify final` and `rerun`. Logs `/tmp/purchase-ready-wo-removal/final.log` and `member-caps-rerun{,2,3,4}.log`: the full gate failed AC19 and AC21 at load 23. File reruns failed AC19 at load 18 and AC19 at load 16. After `ANALYZE`, a rerun failed AC19 and AC21 at load 12. The last rerun gave 18 pass, 0 fail at load 11.

Merge of `origin/main` into `feature/warehouse-access-scope`, 2026-11-22: AC19 failed in the full suite and in three file reruns. The 5-minute load was 6.7 after the gates. `ANALYZE` did not help. The same file passed on `origin/main` and then twice on the merge tree when the load dropped.
