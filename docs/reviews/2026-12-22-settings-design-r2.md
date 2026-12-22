# Review: settings — DESIGN r2

Stage: DESIGN · Reviewer: codex:gpt-6-luna medium, `cli` row (`codex exec -s read-only`, Codex 0.179.0) · Reviewed commit: ce3642a · Date: 2026-12-22

Three slices. A and B answered BLOCKED again (unread). C answered REVISE.

## Slice A reply

```text
Verdict: BLOCKED
Summary: [Certain] The required files exceed the output limit when read together, so I could not verify that every slice file was read completely. The review is incomplete.

Findings:
- id: F1
  severity: high
  rule: -
  path: docs/modules/settings/README.md:1
  evidence: The file output was truncated before the full file could be inspected.
  fix: Review the listed files in separate chunks of at most 300 lines and rerun the checks.

Coverage: docs/modules/settings/README.md (partial); docs/modules/settings/ui.md (partial); docs/modules/rbac/ui.md (partial); apps/web/src/components/layout/sidebar.config.ts (partial); apps/web/src/app/(application)/system-settings.tsx (partial); apps/web/src/features/rbac/role/components/role-account-section.tsx (partial); apps/web/src/features/rbac/role/components/account-assign-picker.tsx (partial); packages/contract/permissions.yaml (partial); docs/modules/act-as/ui.md (partial)
Limitations: BLOCKED because the required files were not fully read.
```

Disposition: unread (BLOCKED). The reviewer said the files were too long for its output.

## Slice B reply

```text
Verdict: BLOCKED  
Summary: **[Certain]** I could not complete the required full-file review within this run. The listed files exist, so the block is not due to a missing file.

Findings:
- id: F1
  severity: high
  rule: -
  path: docs/modules/settings/flow.md:1
  evidence: The required complete review of all slice files and relevant source files was not completed.
  fix: Resume the review by reading each file fully, including the requested sections and source excerpts, before assessing findings.

Coverage: docs/modules/settings/api.md (complete)  
Limitations: The remaining listed files and required rule rows were not fully read or checked.
```

Disposition: unread (BLOCKED). The reviewer read one file and stopped.

## Slice C reply

```text
Verdict: REVISE  
Summary: The data model conflicts with the accepted company scope decision: company-bound writes are described as needing only access to that company, while the decision requires the `company:access:all` key for creating companies and changing global or unbound scopes. The data doc also presents several integrity guarantees without matching enforcement in its specified database constraints or queries.

Findings:
- id: F1
  severity: high
  rule: S09
  path: docs/modules/settings/data.md:75
  evidence: The company row says “`UNIQUE (code)`” and describes company creation without an all-companies constraint; the delete strategy says “hard delete only when no row references it.” ADR 0035 says company creation requires `company:access:all` and out-of-scope writes return 404. The data doc’s later BR27 summary does not specify enforcement for company creation.
  fix: State the all-companies authorization requirement for company creation and its service enforcement alongside the company table and delete strategy.
- id: F2
  severity: medium
  rule: D13
  path: docs/modules/settings/data.md:78
  evidence: The version constraint says the `EXCLUDE` applies where `cancelled_at IS NULL`, while BR8 says “The versions of one parameter at one scope never overlap.” A cancelled row with an overlapping date range is therefore permitted by the stated constraint.
  fix: Clarify that BR8 applies only to non-cancelled versions, or specify another constraint that enforces the broader rule.
- id: F3
  severity: medium
  rule: D14
  path: docs/modules/settings/data.md:78
  evidence: `LockParameterScope` uses an advisory lock before a “check-then-act,” but no stated constraint or query prevents two concurrent transactions from creating overlapping versions if any writer omits that lock. Scenario: a second writer inserts an overlapping range without taking the lock; the partial exclusion constraint may reject it only if both rows are non-cancelled, but the document does not state how that conflict is mapped or that every writer must use the lock.
  fix: Specify that every version writer acquires this lock in the same transaction and map exclusion conflicts to a defined response.
- id: F4
  severity: medium
  rule: D02
  path: docs/modules/settings/data.md:75
  evidence: The `companies` row lists a trigram index for `legal_name`, but its table has no `updated_at` or `updated_by` columns. The backend-database skill requires both on every update and `updated_by` for master data.
  fix: Add the required audit/update columns or state the applicable exception.
- id: F5
  severity: medium
  rule: S11
  path: docs/modules/settings/data.md:95
  evidence: `settings_requests` has a primary key `(account_id, idempotency_key)`, but the document does not define retention or expiry. The delete strategy says it is “never in this job” and calls it a “replay window.” Scenario: after a successful request, the same key remains bound indefinitely, so a later legitimate reuse cannot proceed.
  fix: Define the idempotency-key lifetime and the behavior after expiration, consistent with the stated replay semantics.

Coverage: docs/modules/settings/data.md; docs/architecture/0036-settings-platform-placement.md; docs/architecture/0035-company-access-scope.md; docs/modules/settings/README.md (Business rules and Clarifications); apps/api/migrations/00001_hris_init.sql; apps/api/internal/platform/db/queries.sql; apps/api/internal/platform/rbac/actas.go; apps/api/internal/modules/rbac/queries.sql:60–75; apps/api/internal/archtest/archtest.go; .agents/skills/backend-database/SKILL.md  
Limitations: The supplied source set does not include proposed Settings migrations, Settings queries, UI screens, frontend rule catalogs, or the cited backend rule rows. I could not verify implementation-level enforcement or screen-to-endpoint coverage.```

### Dispositions

- F1 rejected. `data.md` holds tables and constraints, not authorization. BR27 with D5 sets the rule; `api.md` → Master data (POST and DELETE company need `company:access:all`) and `flow.md` → Scope write rule enforce it in the service.
- F2 accepted (clarity). `data.md` → Data rules now says the `EXCLUDE` constraint skips cancelled rows, and the reader ignores them.
- F3 accepted. `data.md` → Data rules now says every version writer takes `LockParameterScope` first, and a remaining `EXCLUDE` violation maps to 409.
- F4 accepted with a corrected rule: the source is `backend-database` step 3 (`updated_at`, `updated_by` for master data), not D02. `data.md` now names the columns and the FK index rule (D02).
- F5 rejected. Each write sends a new UUID; a key is never reused on purpose. A permanent key binding is the safe direction for S11: a replay never repeats an effect. The table grows only with administrator writes.

## Candidate lessons

- Codex `gpt-6-luna` at effort medium answered BLOCKED on 3 of 5 DESIGN slices over two runs, with no finding.
  Candidate: a DESIGN reviewer runs at effort `high` (`.agents/prompt-review.md` rule 7 already proposes it).
