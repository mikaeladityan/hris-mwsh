# Gate protocol (security review and code review, backend and frontend)

`backend-security-review`, `frontend-security-review`, `backend-code-review`, and
`frontend-code-review` share this protocol. Each skill keeps its own checklist and report format.

## Gate position

- Standard and Full: the gate is **fixed**. Bug: the code review gate is fixed too, unless the bug
  report records `Review: none (user decision)` (flow §7).
- Run the gate. Record the findings. Give each finding its disposition. Fix the accepted ones.
- The gate does not wait for the user. It stops only for a blocker of
  `docs/ai-development-flow.md` §5. Examples: a high finding the fix cannot close, a review cap
  reached with high or medium findings open, `BLOCKED`, or a reviewer failure twice.
- Team mode: each position self-reviews its own work first. `docs/team.md` → Review rules assigns
  the CODE reviewer and its exceptions.
- Fast tier, security review: the same checklist runs as the Fast security check (flow §2.1).
  It stops only for a high or medium finding.
- Fast tier, code review: there is no code review gate (flow §2.1). Use the skill only when the
  user asks.

## Code review: reviewer and modes

- The reviewer is the plan's `Code reviewer`, of another model family than the builder
  (`.agents/prompt-review.md`, flow §7). The loop runs until the first `APPROVED` verdict.
- A self-review never closes the gate. When you review code you wrote, say so. Be stricter.
- Modes:
  - **Pending change**: `git diff` and `git diff --staged`, or `git diff <base>...HEAD` for a branch.
  - **Files**: the files the user names, plus the module, route, and feature files they depend on.
  - **Snippet**: only the pasted code. Say which rules you could not check without context.
- A read-only cross-family reviewer runs no tool check and no security scan
  (`.agents/prompt-review.md` → reviewer prompt, item 6). The author runs them and puts the
  output in the review spec. The reviewer reads that evidence.

## Severity

- 🔴 **Critical**: a MUST or MUST NOT rule is violated, or a gate was skipped.
- 🟡 **Should fix**: a SHOULD rule without a reason comment, or a real maintenance risk.
- 🟢 **Nit**: style or naming that no rule covers.

## Report rules

- Cite the rule ID in every finding. Add the checker name when one fired (`A02 (archtest:module-never-imports-module)`).
- Each finding has a location, a rule, a consequence, and a fix.
- Omit empty sections.
- A cross-family gate reviewer reports every finding in one reply (`.agents/prompt-review.md`).
- Backend code review outside a gate: with more than 10 findings in one section, list the first 10.
  Then write "10+".
- No findings: write "No issues found". List the rule IDs you checked and the gate status line.
- A verify report's `Lessons:` line names only lessons written during this gate run.
  `lessons-learned` → Close-out runs once per job.
- When `lessons.ts check` warns that the fold threshold is passed, add `Fold due: N active lessons`.
- In the verify report, identify the evidence you reused. Reuse follows `docs/conventions/testing-policy.md`
  → Bounded execution and verification.
- As a gate reviewer, give the verdict. The author applies the fixes.
- Backend code review outside a gate (the user asked for a review): end with "Saya terapkan
  perbaikannya?" Then wait.

## Security evidence file and scan loop

Write the review record named in `feature-execute` §4 in every run shape. A change to production
source also needs the evidence file that `bun run check:security` reads
(`scripts/check-security-quality.ts`, `EVIDENCE_ROOT`). Flow §7 owns the file name pattern.
The table gives `<track>` per side:

| Side | Source path | `<track>` value |
|---|---|---|
| Backend | `apps/api/internal/` and `apps/api/cmd/` | `be` or `be-<module>` |
| Frontend | `apps/web/src/` | `fe` (one record per gate) |

The file holds these labels:

```
Scope: <apps/api or apps/web paths; frontend: apps/web/src/features/<module>, apps/web/src/app/(application)/<module>>
Skill: <backend-security-review or frontend-security-review>
Findings: <none, or a list with rule IDs; frontend: a numbered list with file:line and rule ID>
Remediation: <the fix per finding, or "none needed">
Re-review: <what was checked again after the fixes, with the scan output>
Status: PASS
```

1. Write `Status: PASS` only when no open finding remains. Each finding has a flow §7
   disposition: accepted and fixed, or rejected with evidence.
2. Commit the source and the evidence before the scan. The scan reads committed refs only (L158).
3. Inline work: run `git fetch origin main staging`.
4. Calculate the merge base of the PR base (`bun scripts/base-branch.ts`, flow §2.0.1) and `HEAD`.
5. Run `bun run check:security -- --base <merge-base> --head HEAD`.
6. If the job uses the `bug-fix` skill, also record the scan output in the bug report's
   `Security:` line.
7. If `Re-review:` already holds this PASS output, stop.
8. Otherwise put the output in `Re-review:`.
9. Commit the evidence update. Run the scan again.
10. If the scan prints the same PASS line, stop. Do not edit the evidence for an identical PASS line.
11. If it fails or differs, fix the cause. Commit the fix. Repeat from step 5.

Fast security check (flow §2.1): with no high or medium finding, continue without a stop.
Standard and Full: continue to the code review gate without a user stop.

Under the `orchestrator`:

- The worker commits the source and the evidence.
- O7 runs the scan. It records the scan output in the ledger.
- If the output differs from `Re-review:`, the orchestrator sends a fix dispatch to the
  evidence owner. The owner updates the file. The owner commits it before the scan runs again.
- The security launch of a worker ends with `Outcome: checkpoint` and fixes nothing
  (`orchestrator` O6, `orchestrator/references/worker-spec.md`). This checkpoint is a hand-back to
  the orchestrator, not a user stop.
- The continuation launch applies the accepted fixes. It runs the final track checks. It ends
  with `Outcome: succeeded`.
