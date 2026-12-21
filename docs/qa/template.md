# QA report — <topic>

- Branch: `<branch>`
- Plan: `docs/plans/<YYYY-MM-DD>-<topic>.md`
- Module docs: `docs/modules/<module>/` (or the plan `## Discovery` for a platform change)
- Tested code commit: `<sha>` — the last commit that changes code. The report commit is always later (L384).
- QA holder: <name> · Mode: <solo | team>
- Result: <PASS | PENDING (user black box sign-off) | FAIL>

## Black box

One row per case. Derive each case from an `AC` row. Cover the main case, negative cases,
boundaries, permissions per role, and no session. Add the loading, error, and empty states that
`ui.md` names, not only data cases (L192). Mark a case PASS only when a saved assertion checks each
Expected clause.

| ID | AC | Steps | Expected | Actual | Result | Evidence |
|---|---|---|---|---|---|---|
| BB1 | AC1 | | | | | |

## White box

One row per `BR` row and per abuse case. Name the test file and the exact test title.

| ID | BR or X | Code location (path:line) | Test that proves it | Result | Note |
|---|---|---|---|---|---|
| WB1 | BR1 | | | | |

## Security evidence

| File | Status line | High or medium closed? |
|---|---|---|
| `docs/reviews/<date>-<topic>-be-security.md` | | |

## Code review

| Record | Target | Verdict | Open items |
|---|---|---|---|

## Findings

| ID | Severity | Finding | Status |
|---|---|---|---|
| Q1 | | | open / fixed in `<sha>` / accepted by the user |

## Sign-off

- QA: <name>, <YYYY-MM-DD>
- Black box (solo mode: the user): <PENDING | name, date>
