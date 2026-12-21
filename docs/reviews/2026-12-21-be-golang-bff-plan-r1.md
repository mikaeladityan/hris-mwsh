# PLAN review r1 — be-golang-bff

Reviewed SHA: 7f04d1e · Reviewer: Codex CLI 0.179.0, gpt-6-luna, effort medium, `-s read-only` · Author: Claude Code (opus)

Verdict: REVISE  
Summary: **[Certain]** T15’s verification invokes scripts the plan deletes, and its TypeScript API removal gate does not prove parity for every route test. **[Certain]** The listed task verifications do not establish that every abuse case is covered by an implementation check.

Findings:
- id: F1
  severity: high
  rule: BR13, AC15
  path: docs/plans/2026-12-21-be-golang-bff.md:57
  evidence: T15 deletes `apps/api/scripts/` and changes `scripts/check-parity.ts`, but its verification runs `bun scripts/check-parity.ts` without `--strict`. The script’s Prisma checks are being removed by this task, and the plan does not identify a replacement check that proves every BR1 route test passed before deleting the TypeScript API.
  fix: Make the parity gate explicit and blocking before deletion. Name the Go test inventory or equivalent evidence that covers every current route test, and run the updated strict parity check.

- id: F2
  severity: medium
  rule: X3, BR6
  path: docs/plans/2026-12-21-be-golang-bff.md:62
  evidence: T20’s positive control checks that `createServerFn` exists, but no task verification attempts an unallowlisted path or host and asserts refusal. T29 says X1–X6 are checked, but does not name the X3 test or its result.
  fix: Add an explicit T17 or T20 verification that submits an unallowlisted path and host and expects refusal. Link that check to X3 in T29.

Coverage: Read the required repo instructions, flow/team guidance, feature-plan skill and checks, the complete plan, ADRs 0031–0034, and both DESIGN review records. Checked the plan’s task ordering, declared ownership, skill and verification columns, BR/AC/X mappings, and relevant named code references in the plan and ADRs.

Limitations: The required current-source inspection is incomplete. The combined file read was truncated, so I could not verify the plan’s claims against the requested source trees and CI workflow. I did not run tests or gates, change files, or run Git.

## Dispositions

- F1 (high): accepted. T14 adds the `ported-tests.txt` inventory and a test that maps every TypeScript test
  file to a Go test or a new home with a reason. T15 runs that test before the deletion as a blocking step and
  runs `check-parity.ts --strict` with its new spec and Go module checks after it.
- F2 (medium): accepted. T17 tests that the wrapper refuses an absolute URL, another host, and a path that
  is not in the contract `paths` (X3, AC7). T29 names one test per abuse case.
