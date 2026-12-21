# Review: deps-audit, round 1 (DESIGN, workflow-docs)

Reviewed commit: d43358c
Reviewer: codex:gpt-6-luna, effort medium, `codex exec -s read-only` in a detached review worktree
Author: claude:opus-5-5

```text
Verdict: REVISE
Summary: The dependency changes match the plan’s advisory fixes, and the semver override is scoped to 7.x. One audit-ignore row fails the documented acceptance condition; the plan also describes `exceljs` as still installed after the diff removes it.

Findings:
- id: F1
  severity: medium
  rule: Audit ignores
  path: .agents/skills/backend-dev-flow/references/dependencies.md:23
  evidence: The `GHSA-c859-jr93-m5j4` row says the user accepted it on 2026-12-21 in plan T2, but the plan’s T2 removes `exceljs`; it does not record user acceptance of this advisory. The audit-ignore rule requires user acceptance.
  fix: Record explicit user acceptance of this advisory in the plan, or remove the ignore row and its matching `--ignore` argument.
- id: F2
  severity: low
  rule: -
  path: docs/plans/2026-12-21-deps-audit.md:19
  evidence: The plan says `exceljs` is a production dependency, but T2 removes `exceljs` from `apps/api/package.json`; the sentence describes the pre-change state without marking it as such.
  fix: Clarify that `exceljs` was a production dependency before T2, or update the wording to describe the post-change state.

Coverage: `docs/plans/2026-12-21-deps-audit.md`, `package.json`, `apps/web/package.json`, `apps/api/package.json`, `apps/api/src/lib/csv.ts`, `.agents/skills/backend-dev-flow/references/dependencies.md`; searched `apps/api/src` and `apps/api/scripts` for `workbookToCsvBuffer` and `lib/csv` imports, and searched docs, skills, and app files for `exceljs`.

Limitations: The specified diff `/tmp/hris-gobff/review-deps-d43358c.diff` was not opened, so I could not independently verify that every changed line matches the plan or inspect the removed helper and test cases. I did not run Git, tests, or gates.```

## Dispositions

- F1 (medium): ACCEPT. The user accepted the ignore during T2 (answer in the session); the plan did not record it. Fixed in 6348c85: Clarification C1 in the plan.
- F2 (low): ACCEPT. The Design wording now says "before T2" (6348c85).
