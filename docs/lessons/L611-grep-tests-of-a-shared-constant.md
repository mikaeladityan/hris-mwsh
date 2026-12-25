# L611 — A changed menu constant left a red test in another folder

Date: 2026-12-25 · Area: frontend · Source: verify · Status: active
Keywords: constant, export, scoped, affected, menu, test:logic

## Symptom

The full logic suite failed after two commits. `me/announcement/navigation.test.ts` still expected the old order of `EMPLOYEE_NAV_ITEMS`.

## Cause

The build ran the test folders of the changed features only. The test of the constant is in the folder of another feature.

## Rule

After you change an exported constant, grep its name in the test folder and run every hit.

## Guard

The full `test:logic` run of `frontend-verify` finds it, but late. No earlier guard yet.

## Evidence

Commit `57150079`: the test expects Beranda first.
