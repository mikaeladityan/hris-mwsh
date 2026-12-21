# QA reports

One QA report per branch: `docs/qa/<YYYY-MM-DD>-<topic>.md`, from `template.md`. The `QA`
position writes it (`docs/team.md` → Ownership per position). It is the final review of all
work on the branch, before the end stop.

## When a report is required

| Mode | Tier | Required when |
|---|---|---|
| `team` | Standard, Full | Always |
| `solo` | Standard, Full | An endpoint, a screen, or a form changes. The agent fills white box; the user signs black box |
| Any | Fast, Bug | Not required. The plan mini `## Record` holds the verify output. Write a report when the user asks |

A required report that does not exist blocks `branch-finish` §5 (end stop).

## Black box testing

Black box testing checks behavior from the outside, without the code. Run it manually in the
web app or with the API (Postman collection or `curl`). Derive every case from an `AC` row of
the module `README.md`.

Cover, for each AC:

- The main case: valid input, expected output.
- Negative cases: invalid, missing, and duplicate input; the expected error message or status.
- Boundary cases: minimum, maximum, zero, empty list, long text, date edges.
- Permissions per role: a role with the permission (allowed), a role without it (403 or hidden
  action), no session (401 or redirect to login).
- States: the empty, loading, and error states of the screen (`docs/DESIGN.md`).

Each case has an ID `BB<n>`, the AC it proves, the steps, the expected result, the actual
result, PASS or FAIL, and evidence (screenshot path, response excerpt, or test name).
Mark a case PASS only when a saved assertion checks each Expected clause (L379). Store screenshots,
the harness and its state under `.design-board/qa/<topic>/`, never `/tmp`: a restart deletes `/tmp` (L208). Never put
a password, token, cookie, or reset link in the evidence.

## White box testing

White box testing checks the code paths. Read the diff (`git diff <base>..<head>`), the tests,
and the security review evidence. Derive every row from a `BR` row of the module `README.md`
and from the changed functions.

Cover:

- Code paths: each changed service function and its branches (`if`, `switch`, early return).
- Condition branches: both sides of each business-rule condition have a test.
- Test coverage per BR and AC: name the test file and quote the exact test title that proves it,
  with no ellipsis (L508). A BR without a test is a FAIL.
- Error paths: each `AppError` the service throws, P2002 and P2025 mapping, transaction
  rollback, lock release in `finally`.
- Security checklist results: the `backend-security-review` and `frontend-security-review`
  evidence files exist, and every high or medium finding is closed.

Each row has an ID `WB<n>`, the BR or AC it covers, the code location (`path:line`), the test
that proves it, PASS or FAIL, and a note.
Before you commit a generated QA table, check that every `BB` and `WB` row has the header cell
count (L517).

## Findings and result

- A finding has an ID `Q<n>`, a severity (high, medium, low), and a status (open, fixed in
  `<sha>`, accepted by the user).
- Result PASS: every BB and WB row is PASS, and no high or medium finding is open.
- Result PENDING (solo mode only): every row is PASS except the black box sign-off, which the
  user gives in the end stop. Write PASS and the sign-off after the answer, before `Ready for PR`.
- QA sign-off: the QA holder writes the name and date. In `solo` mode the user signs the black
  box part.
- A FAIL goes back to the position that owns the failing output (`docs/team.md` → Hand-offs).
  QA does not fix code (`docs/team.md` → Position boundary).
