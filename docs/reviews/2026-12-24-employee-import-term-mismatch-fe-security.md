# Frontend security review: employee import term mismatch (fe track, T1)

Date: 2026-12-24 · Branch: `bugfix/employee-import-term-mismatch` · Plan: `docs/plans/2026-12-24-employee-import-term-mismatch.md` (T1)

Scope: `apps/web`
Skill: frontend-security-review

## Change reviewed

Text only. Four Indonesian strings change from "Pola kerja" to "Mode kerja":
`IMPORT_ISSUE_MESSAGES.WORK_ARRANGEMENT_NOT_FOUND` (`import.labels.ts`), `IMPORT_ERROR_TEXT.IMPORT_PARAMETERS_REQUIRED` (`use.import-form.ts`), and two mirrors in tests.
A shared form message (`packages/shared`, same wording) changes in the same branch; it is not part of this scope.

## Checklist result

1. Authorization: no route, server function, permission key, or `<Can>` changes.
2. Session and tokens: no change. No cookie, no token.
3. BFF boundary: no server function changes. The upload fields stay `company_code` and `work_arrangement`.
4. Env: no new variable.
5. Rendering: fixed strings in React text. No `dangerouslySetInnerHTML`. The messages hold no cell value.
6. Redirects: none.
7. Errors: fixed texts only; the API message is not shown for the changed code.
8. Client trust: no new field, no new input.
9. Uploads: none changed.
10. Dependencies: none added.

Findings: none — checked: the diff of `apps/web/src` (two string literals) and the greps of `frontend-verify` (`verify-greps.ts --include-ui`: no hit).

Remediation: none needed; no finding.

Re-review: not needed; a second pass finds no source change after this review.

Status: PASS
