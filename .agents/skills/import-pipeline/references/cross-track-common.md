# Cross-track skills — common rules

These rules apply to `import-pipeline`, `export-csv`, `print-report`, `sheet-sync`, and
`file-upload`. Each skill keeps only what differs.

## Tier

- flow §2 owns the tier rules, Full included. With several triggers, the highest tier applies.
- A new endpoint of these features is **Standard** at least.
- Each skill names its own extra triggers.

## Contract lock

The `contract` task commits the skill's contract items in one commit before any `fe` task
starts (H07, L111). Each skill lists its items and their order. The rules of the lock (no route,
the parity check in the `fe` worktree) are in `feature-plan` → Task rules, rule 2, and flow §6.2.

Migration in the `contract` task, when one is needed:

- Worker-owned: follow `orchestrator` O4 for the whole path. It applies the migration to the track
  test database and runs `bun run test:migration`.
- Inline: create it per `backend-database` → Migration workflow (D01). Read its SQL.
  Then apply the migration to the development database.
  Apply it to the track test database before you check its status. Then run `bun run test:migration` from `apps/api`.

Without a migration, drop these steps. Record the inspected model instead (flow §6.2 step 1).

## Tests and QA

- Test-first per `docs/conventions/testing-policy.md`. Add a component test only for behavior
  risk (FQ02).
- QA black box: the feature is user-facing. Add its cases to the QA report (`docs/qa/`) when
  `docs/qa/README.md` requires a QA report. On Fast or Bug without a report, record the checks
  in the plan mini `## Record`. Write no new UIT document (`feature-plan` rule 5).

## Plan rows

Each skill lists its example task rows. Add the `self-review` and `hand-off` rows of each
position group from the `feature-plan` template (`.agents/skills/feature-plan/templates/plan.md`).
The black box and white box rows exist only when `docs/qa/README.md` requires a QA report.
Otherwise the plan records `QA report: n/a — <reason>`, and `feature-plan` → Task rules, rule 0
sets the QA rows. Do not copy the template's black box and white box rows.

## Drift

Each skill lists the drift between its implementations that still affects new work. Do not fix
drift inside an unrelated task. Name it in the plan as a follow-up.
